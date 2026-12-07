import { useEffect } from "react";

/** Run `fn` right after mount, then every `ms` (pass 0 to run once). */
export function usePoll(fn: () => unknown, ms: number) {
  useEffect(() => {
    const first = setTimeout(fn, 0);
    const timer = ms > 0 ? setInterval(fn, ms) : undefined;
    return () => {
      clearTimeout(first);
      clearInterval(timer);
    };
  }, [fn, ms]);
}
