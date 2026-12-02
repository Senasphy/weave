import { NextRequest, NextResponse } from 'next/server';
import { serverStore } from '@/lib/server-store';
import { auth } from '@/lib/auth';
import { getSessionCookie } from 'better-auth/cookies';

function normalizeOrigin(origin: string): string {
  return origin.trim().replace(/^['"]|['"]$/g, '').replace(/\/+$/, '').toLowerCase();
}

function matchOriginPattern(pattern: string, origin: string): boolean {
  const normOrigin = normalizeOrigin(origin);
  const normPattern = normalizeOrigin(pattern);
  if (!normPattern || !normOrigin) return false;
  if (normPattern === '*' || normPattern === normOrigin) return true;

  // Support bare domain pattern e.g. "weave-jet-three.vercel.app"
  if (!normPattern.startsWith('http://') && !normPattern.startsWith('https://')) {
    if (normOrigin === `https://${normPattern}` || normOrigin === `http://${normPattern}`) {
      return true;
    }
  }

  // Wildcard pattern matching e.g. "https://*.example.com" or "*.example.com"
  if (normPattern.includes('*')) {
    let requiredScheme = '';
    let hostPat = normPattern;
    if (hostPat.startsWith('https://')) {
      requiredScheme = 'https:';
      hostPat = hostPat.slice('https://'.length);
    } else if (hostPat.startsWith('http://')) {
      requiredScheme = 'http:';
      hostPat = hostPat.slice('http://'.length);
    }

    try {
      const url = new URL(normOrigin);
      if (requiredScheme && url.protocol !== requiredScheme) return false;
      const reqHost = url.hostname;
      if (hostPat.startsWith('*.')) {
        const suffix = hostPat.slice(1); // .example.com
        if (reqHost.endsWith(suffix)) return true;
      }
    } catch {}
  }
  return false;
}

function getCorsHeaders(req?: Request): HeadersInit {
  let allowAllOrigins = false;
  const configuredPatterns: string[] = [
    'http://localhost:3000',
    'http://localhost:3456',
    'http://localhost:8080',
    'http://127.0.0.1:3000',
    'http://127.0.0.1:3456',
    'http://127.0.0.1:8080',
    'https://weave-orchestrator-main.vercel.app',
    'https://weave-jet-three.vercel.app',
  ];

  if (process.env.VERCEL_PROJECT_PRODUCTION_URL) {
    configuredPatterns.push(`https://${normalizeOrigin(process.env.VERCEL_PROJECT_PRODUCTION_URL)}`);
  }
  if (process.env.VERCEL_URL) {
    configuredPatterns.push(`https://${normalizeOrigin(process.env.VERCEL_URL)}`);
  }

  if (process.env.NEXT_PUBLIC_APP_URL) {
    const trimmed = normalizeOrigin(process.env.NEXT_PUBLIC_APP_URL);
    if (trimmed) configuredPatterns.push(trimmed);
  }
  if (process.env.APP_URL) {
    const trimmed = normalizeOrigin(process.env.APP_URL);
    if (trimmed) configuredPatterns.push(trimmed);
  }
  if (process.env.ALLOWED_ORIGINS) {
    for (const o of process.env.ALLOWED_ORIGINS.split(',')) {
      const trimmed = normalizeOrigin(o);
      if (trimmed === '*') {
        allowAllOrigins = true;
      } else if (trimmed) {
        configuredPatterns.push(trimmed);
      }
    }
  }

  const origin = req?.headers.get('origin');
  const headers: Record<string, string> = {
    'Access-Control-Allow-Methods': 'GET, POST, PUT, DELETE, PATCH, OPTIONS',
    'Access-Control-Allow-Headers': 'Content-Type, Authorization, X-Workspace-ID, Last-Event-ID, X-CSRF-Token',
    'Access-Control-Expose-Headers': 'Link, Last-Event-ID',
    'Vary': 'Origin',
  };

  if (origin) {
    const isAllowed = allowAllOrigins || configuredPatterns.some((p) => matchOriginPattern(p, origin));
    if (isAllowed) {
      headers['Access-Control-Allow-Origin'] = origin;
      headers['Access-Control-Allow-Credentials'] = 'true';
    }
  }

  return headers;
}

function json(data: unknown, status = 200, req?: Request) {
  return NextResponse.json(data, {
    status,
    headers: getCorsHeaders(req),
  });
}

function error(detail: string, status = 400, req?: Request) {
  return NextResponse.json({ detail }, {
    status,
    headers: getCorsHeaders(req),
  });
}

function getBackendBase(): string | null {
  const backend = process.env.BACKEND_URL || process.env.API_URL || process.env.NEXT_PUBLIC_API_URL;
  if (!backend) {
    if (process.env.NODE_ENV === 'production') {
      return null;
    }
    return 'http://localhost:8080/v1';
  }
  let raw = backend.trim().replace(/^['"]|['"]$/g, '').replace(/\/+$/, '');
  if (!raw.startsWith('http://') && !raw.startsWith('https://')) {
    const isLocal = raw.includes('localhost') || raw.includes('127.0.0.1');
    raw = isLocal ? `http://${raw}` : `https://${raw}`;
  }
  return raw.endsWith('/v1') ? raw : `${raw}/v1`;
}

// SMELL-1 fix: Proxy Next.js API requests directly to the real Go backend orchestrator
async function proxyToBackend(req: NextRequest, slug: string[]): Promise<Response | null> {
  const backendBase = getBackendBase();
  if (!backendBase) {
    return null;
  }
  const path = slug.join('/');
  const query = req.nextUrl.search;
  const targetUrl = `${backendBase}/${path}${query}`;

  const headers = new Headers();
  for (const [key, value] of req.headers.entries()) {
    const lower = key.toLowerCase();
    if (
      lower !== 'host' &&
      lower !== 'connection' &&
      lower !== 'keep-alive' &&
      lower !== 'transfer-encoding' &&
      lower !== 'content-length'
    ) {
      headers.set(key, value);
    }
  }

  try {
    const session = await auth.api.getSession({ headers: req.headers }).catch(() => null);
    let token = (session?.session as { token?: string })?.token;
    if (!token) {
      const rawCookie = getSessionCookie(req);
      if (rawCookie) {
        token = rawCookie.startsWith('s:') ? rawCookie.slice(2).split('.')[0] : rawCookie.split('.')[0];
      }
    }
    if (token && !headers.has('Authorization')) {
      headers.set('Authorization', `Bearer ${token}`);
    }
  } catch {}

  try {
    let body: BodyInit | undefined;
    if (req.method !== 'GET' && req.method !== 'HEAD') {
      body = await req.arrayBuffer();
    }

    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 6000);

    const backendRes = await fetch(targetUrl, {
      method: req.method,
      headers,
      body,
      signal: controller.signal,
      // @ts-expect-error duplex required for streaming bodies in Node
      duplex: 'half',
    });
    clearTimeout(timer);

    const resHeaders = new Headers(backendRes.headers);
    const cors = getCorsHeaders(req);
    Object.entries(cors).forEach(([k, v]) => {
      if (typeof v === 'string') resHeaders.set(k, v);
    });

    return new Response(backendRes.body, {
      status: backendRes.status,
      statusText: backendRes.statusText,
      headers: resHeaders,
    });
  } catch (err) {
    console.warn(`[Proxy] Connection failed to ${targetUrl}:`, err);
    if (!isMockFallbackEnabled()) {
      return NextResponse.json(
        {
          error: 'Bad Gateway',
          detail: 'Unable to reach the Weave backend service. The server may still be starting up or temporarily offline.',
        },
        { status: 502, headers: getCorsHeaders(req) }
      );
    }
    return null;
  }
}

function isMockFallbackEnabled(): boolean {
  if (process.env.DISABLE_MOCK_FALLBACK === 'true') return false;
  if (process.env.ENABLE_MOCK_FALLBACK === 'true') return true;
  return process.env.NODE_ENV !== 'production';
}

export async function OPTIONS(req: NextRequest) {
  return new Response(null, {
    status: 204,
    headers: getCorsHeaders(req),
  });
}

export async function GET(
  req: NextRequest,
  { params }: { params: Promise<{ slug?: string[] }> }
) {
  const { slug = [] } = await params;
  const path = slug.join('/');

  // Proxy to real Go backend first
  const proxied = await proxyToBackend(req, slug);
  if (proxied) return proxied;

  if (!isMockFallbackEnabled()) {
    return error('Backend service unavailable', 503, req);
  }

  const searchParams = req.nextUrl.searchParams;

  // GET /api/v1/healthz
  if (path === 'healthz' || path === 'readyz') {
    return json({ status: 'ok' });
  }

  // GET /api/v1/me
  if (path === 'me') {
    try {
      const session = await auth.api.getSession({ headers: req.headers }).catch(() => null);
      if (session?.user) {
        return json({
          authenticated: true,
          user_id: session.user.id,
          user_name: session.user.name,
          user_email: session.user.email,
          active_organization_id: (session.session as { activeOrganizationId?: string })?.activeOrganizationId || 'org_weave_internal',
          workspace_id: '00000000-0000-0000-0000-000000000001',
          workspace_name: 'Production',
          expires_at: session.session.expiresAt.toISOString(),
        });
      }
    } catch {
      // Fall through to unauthenticated
    }
    return json({
      authenticated: false,
      workspace_id: '00000000-0000-0000-0000-000000000001',
    });
  }

  // GET /api/v1/models
  if (path === 'models') {
    return json(serverStore.listModels());
  }

  // GET /api/v1/gates
  if (path === 'gates') {
    return json(serverStore.listGates());
  }

  // GET /api/v1/workflows
  if (path === 'workflows') {
    return json(serverStore.listWorkflows());
  }

  // GET /api/v1/workflows/:id
  if (slug.length === 2 && slug[0] === 'workflows') {
    const wf = serverStore.getWorkflow('00000000-0000-0000-0000-000000000001', slug[1]);
    if (!wf) return error('Workflow not found', 404);
    return json(wf);
  }

  // GET /api/v1/workflows/:id/draft
  if (slug.length === 3 && slug[0] === 'workflows' && slug[2] === 'draft') {
    const draft = serverStore.getWorkflowDraft('00000000-0000-0000-0000-000000000001', slug[1]);
    if (!draft) return error('Workflow draft not found', 404);
    return json(draft);
  }

  // GET /api/v1/workflows/:id/versions
  if (slug.length === 3 && slug[0] === 'workflows' && slug[2] === 'versions') {
    return json(serverStore.listVersions(slug[1]));
  }

  // GET /api/v1/workflows/:id/versions/:v
  if (slug.length === 4 && slug[0] === 'workflows' && slug[2] === 'versions') {
    const versionNum = parseInt(slug[3], 10);
    const ver = serverStore.getVersion(slug[1], versionNum);
    if (!ver) return error('Workflow version not found', 404);
    return json(ver);
  }

  // GET /api/v1/runs
  if (path === 'runs') {
    const status = searchParams.get('status') || undefined;
    return json(serverStore.listRuns('00000000-0000-0000-0000-000000000001', status));
  }

  // GET /api/v1/runs/:id
  if (slug.length === 2 && slug[0] === 'runs') {
    const run = serverStore.getRun(slug[1]);
    if (!run) return error('Run not found', 404);
    return json(run);
  }

  // GET /api/v1/runs/:id/events or stream
  if (slug.length === 3 && slug[0] === 'runs' && (slug[2] === 'events' || slug[2] === 'stream')) {
    const runId = slug[1];
    const afterSeq = parseInt(searchParams.get('after_seq') || '0', 10);
    const events = serverStore.getRunEvents(runId, afterSeq);

    const acceptHeader = req.headers.get('accept') || '';
    if (acceptHeader.includes('text/event-stream') || slug[2] === 'stream') {
      const encoder = new TextEncoder();
      const stream = new ReadableStream({
        start(controller) {
          for (const ev of events) {
            controller.enqueue(encoder.encode(`data: ${JSON.stringify(ev)}\n\n`));
          }
          controller.close();
        },
      });
      return new Response(stream, {
        headers: {
          'Content-Type': 'text/event-stream',
          'Cache-Control': 'no-cache, no-transform',
          'Connection': 'keep-alive',
          ...getCorsHeaders(req),
        },
      });
    }

    return json(events);
  }

  return error(`Not found: GET /api/v1/${path}`, 404);
}

export async function POST(
  req: NextRequest,
  { params }: { params: Promise<{ slug?: string[] }> }
) {
  const { slug = [] } = await params;
  const path = slug.join('/');

  const proxied = await proxyToBackend(req, slug);
  if (proxied) return proxied;

  if (!isMockFallbackEnabled()) {
    return error('Backend service unavailable', 503, req);
  }

  let body: any = {};
  try {
    body = await req.json();
  } catch {
    body = {};
  }

  // POST /api/v1/workflows
  if (path === 'workflows') {
    if (!body.name) return error('Workflow name is required', 400);
    const wf = serverStore.createWorkflow(
      '00000000-0000-0000-0000-000000000001',
      body.name,
      body.description,
      body.initial_graph
    );
    return json(wf, 201);
  }

  // POST /api/v1/workflows/:id/validate
  if (slug.length === 3 && slug[0] === 'workflows' && slug[2] === 'validate') {
    const workflowId = slug[1];
    const wf = serverStore.getWorkflow('00000000-0000-0000-0000-000000000001', workflowId);
    const graphToValidate = body?.nodes ? body : wf?.draft_graph;
    if (!graphToValidate) return error('No graph provided for validation', 400);
    const validation = serverStore.validateWorkflow(graphToValidate);
    return json(validation);
  }

  // POST /api/v1/workflows/:id/publish
  if (slug.length === 3 && slug[0] === 'workflows' && slug[2] === 'publish') {
    const workflowId = slug[1];
    const version = serverStore.publishWorkflow('00000000-0000-0000-0000-000000000001', workflowId);
    if (!version) return error('Validation failed or workflow draft not found', 400);
    return json(version, 201);
  }

  // POST /api/v1/workflows/:id/versions/:v/runs
  if (slug.length === 5 && slug[0] === 'workflows' && slug[2] === 'versions' && slug[4] === 'runs') {
    const workflowId = slug[1];
    const versionNumber = parseInt(slug[3], 10);
    const run = serverStore.createRun(
      '00000000-0000-0000-0000-000000000001',
      workflowId,
      versionNumber,
      body
    );
    return json(run, 201);
  }

  // POST /api/v1/runs/:id/cancel
  if (slug.length === 3 && slug[0] === 'runs' && slug[2] === 'cancel') {
    const success = serverStore.cancelRun(slug[1]);
    if (!success) return error('Run not found or cannot be cancelled', 404);
    return json({ status: 'cancelled' });
  }

  // POST /api/v1/runs/:id/replay
  if (slug.length === 3 && slug[0] === 'runs' && slug[2] === 'replay') {
    const replayed = serverStore.replayRun(slug[1]);
    if (!replayed) return error('Run not found or cannot be replayed', 404);
    return json({ replay_mode: 'deterministic', state: replayed });
  }

  // POST /api/v1/gates/:id/resolve
  if (slug.length === 3 && slug[0] === 'gates' && slug[2] === 'resolve') {
    const gateId = slug[1];
    const { resolution, actor, payload } = body || {};
    if (!resolution || !['approve', 'reject', 'edit'].includes(resolution)) {
      return error('Invalid resolution. Must be approve, reject, or edit.', 400);
    }
    const success = serverStore.resolveGate(gateId, resolution, actor || 'user', payload);
    if (!success) return error('Gate not found or already resolved', 404);
    return json({ status: 'resolved', gate_id: gateId });
  }

  return error(`Not found: POST /api/v1/${path}`, 404);
}

export async function PUT(
  req: NextRequest,
  { params }: { params: Promise<{ slug?: string[] }> }
) {
  const { slug = [] } = await params;

  const proxied = await proxyToBackend(req, slug);
  if (proxied) return proxied;

  if (!isMockFallbackEnabled()) {
    return error('Backend service unavailable', 503, req);
  }

  let body: any = {};
  try {
    body = await req.json();
  } catch {
    body = {};
  }

  // PUT /api/v1/workflows/:id/draft
  if (slug.length === 3 && slug[0] === 'workflows' && slug[2] === 'draft') {
    const success = serverStore.updateWorkflowDraft('00000000-0000-0000-0000-000000000001', slug[1], body);
    if (!success) return error('Workflow not found', 404);
    return json({ status: 'saved' });
  }

  return error('Not found', 404);
}

export async function DELETE(
  req: NextRequest,
  { params }: { params: Promise<{ slug?: string[] }> }
) {
  const { slug = [] } = await params;
  const proxied = await proxyToBackend(req, slug);
  if (proxied) return proxied;

  if (!isMockFallbackEnabled()) {
    return error('Backend service unavailable', 503, req);
  }
  return error('Not found', 404);
}

export async function PATCH(
  req: NextRequest,
  { params }: { params: Promise<{ slug?: string[] }> }
) {
  const { slug = [] } = await params;
  const proxied = await proxyToBackend(req, slug);
  if (proxied) return proxied;

  if (!isMockFallbackEnabled()) {
    return error('Backend service unavailable', 503, req);
  }
  return error('Not found', 404);
}
