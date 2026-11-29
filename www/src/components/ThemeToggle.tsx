"use client";

import React, { useEffect, useState } from "react";
import { useTheme } from "next-themes";

export function ThemeToggle() {
  const [mounted, setMounted] = useState(false);
  const { resolvedTheme, setTheme } = useTheme();

  useEffect(() => {
    setMounted(true);
  }, []);

  if (!mounted) {
    return (
      <div className="h-9 w-[104px] rounded-[4px] border border-cloud-200 dark:border-cloud-50/15 bg-cloud-100/50 dark:bg-umber-800/50" />
    );
  }

  const isDark = resolvedTheme === "dark";

  return (
    <div
      role="group"
      aria-label="Theme"
      className="inline-flex h-9 items-center rounded-[4px] border border-cloud-300/80 dark:border-cloud-50/15 bg-cloud-100/70 dark:bg-umber-800/80 p-0.5 text-[12px] font-medium"
    >
      <button
        type="button"
        onClick={() => setTheme("light")}
        aria-pressed={!isDark}
        className={`h-full px-2.5 rounded-[2px] transition-colors cursor-pointer ${
          !isDark
            ? "bg-umber-800 text-cloud-50"
            : "text-cloud-300 hover:text-cloud-50"
        }`}
      >
        Light
      </button>
      <button
        type="button"
        onClick={() => setTheme("dark")}
        aria-pressed={isDark}
        className={`h-full px-2.5 rounded-[2px] transition-colors cursor-pointer ${
          isDark
            ? "bg-cloud-100 text-umber-900"
            : "text-mid-brown hover:text-umber-800"
        }`}
      >
        Dark
      </button>
    </div>
  );
}
