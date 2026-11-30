'use client';

import React, { memo } from 'react';
import { Handle, Position, NodeProps } from '@xyflow/react';
import { Clock, UserCheck } from 'lucide-react';
import { motion } from 'framer-motion';
import { Node as GraphNode } from '@/lib/types';
import { cn } from '@/lib/cn';

export const GateNode = memo(({ data, selected }: NodeProps) => {
  const node = data as unknown as GraphNode;

  return (
    <motion.div
      initial={{ opacity: 0, scale: 0.98 }}
      animate={{ opacity: 1, scale: 1 }}
      transition={{ duration: 0.15, ease: 'easeOut' }}
      tabIndex={0}
      role="region"
      aria-label={`Human Review Gate Node: ${node.label || node.id}`}
      className={cn(
        'group relative w-[260px] rounded-[8px] bg-card border select-none transition-colors duration-200 overflow-hidden shadow-card',
        selected
          ? 'border-foreground ring-1 ring-foreground/20'
          : 'border-border hover:border-foreground/30'
      )}
    >
      {/* Top accent bar */}
      <div className="h-0.5 bg-border" />

      {/* Target handle */}
      <Handle
        type="target"
        position={Position.Left}
        id="target"
        aria-label="Input handle"
        className="!w-2.5 !h-2.5 !bg-muted-foreground !border-2 !border-card !rounded-full transition-all hover:!scale-125 hover:!bg-foreground"
      />

      {/* Header */}
      <div className="px-3.5 py-2.5 border-b border-border/80 flex items-center justify-between bg-secondary/35">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="w-6 h-6 rounded-[4px] border border-border bg-secondary text-foreground flex items-center justify-center shrink-0">
            <UserCheck className="w-3.5 h-3.5" />
          </div>
          <span className="text-xs font-semibold text-foreground truncate max-w-[130px]">
            {node.label || node.id}
          </span>
        </div>

        {/* Gate badge */}
        <span className="text-[10px] font-mono px-2 py-0.5 rounded-[4px] bg-secondary border border-border text-muted-foreground shrink-0 font-medium">
          gate
        </span>
      </div>

      {/* Body */}
      <div className="p-3 space-y-2.5">
        {/* Gate Prompt text */}
        <p className="text-xs text-foreground font-medium line-clamp-2 bg-secondary/60 border border-border/60 rounded-[4px] p-2.5 leading-relaxed">
          &quot;{node.prompt || 'Review and approve transition.'}&quot;
        </p>

        {/* Meta badges */}
        <div className="flex items-center gap-1.5 text-[10px] font-mono text-muted-foreground flex-wrap">
          {node.allow_edit && (
            <span className="rounded-[4px] bg-secondary border border-border text-muted-foreground px-2 py-0.5">
              payload editable
            </span>
          )}
          {node.timeout_seconds && (
            <span className="inline-flex items-center gap-1 rounded-[4px] bg-secondary border border-border text-muted-foreground px-2 py-0.5">
              <Clock className="w-2.5 h-2.5 text-muted-foreground/60" />
              <span>{node.timeout_seconds}s timeout</span>
            </span>
          )}
        </div>
      </div>

      {/* Source handles */}
      <div className="relative">
        <Handle
          type="source"
          position={Position.Right}
          id="on_success"
          aria-label="Approve handle"
          className="!top-[-14px] !w-2.5 !h-2.5 !bg-foreground !border-2 !border-card !rounded-full transition-all hover:!scale-125"
        />
        <Handle
          type="source"
          position={Position.Right}
          id="on_failure"
          aria-label="Reject handle"
          className="!top-[4px] !w-2.5 !h-2.5 !bg-destructive !border-2 !border-card !rounded-full transition-all hover:!scale-125"
        />
      </div>
    </motion.div>
  );
});

GateNode.displayName = 'GateNode';
