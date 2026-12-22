"use client";

import { useEffect, useRef, useState } from "react";
import { announcement, formatCountdown, isWarning, remainingMs } from "@/lib/mock/timer";

/**
 * The countdown. It redraws once a second from the server's deadline and the measured gap
 * between the two clocks, and tells its parent once when the time is gone. Screen readers
 * hear it at five minutes and at one minute, not every second.
 */
export function MockTimer({ deadlineAt, offset, onExpire }: { deadlineAt: string; offset: number; onExpire: () => void }) {
  const [left, setLeft] = useState(() => remainingMs(deadlineAt, offset, Date.now()));
  const [spoken, setSpoken] = useState("");
  const previous = useRef(left);
  const expired = useRef(false);
  const expire = useRef(onExpire);
  useEffect(() => {
    expire.current = onExpire;
  });

  useEffect(() => {
    const tick = () => {
      const now = remainingMs(deadlineAt, offset, Date.now());
      const say = announcement(previous.current, now);
      if (say) setSpoken(say);
      previous.current = now;
      setLeft(Math.ceil(now / 1000) * 1000);
      // After a re-sync that gave time back, running out is reported again.
      if (now > 0) expired.current = false;
      else if (!expired.current) {
        expired.current = true;
        expire.current();
      }
    };
    tick();
    const id = setInterval(tick, 250);
    return () => clearInterval(id);
  }, [deadlineAt, offset]);

  const warning = isWarning(left);
  const text = formatCountdown(left);
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <span className={`text-2xs ${warning ? "font-bold text-orange" : "text-nav-idle"}`}>{warning ? "Time is nearly up" : "Time left"}</span>
      <span role="timer" aria-label={`Time left ${text}`} data-testid="timer" data-warning={warning} className={`font-display text-xl leading-none font-bold tabular-nums ${warning ? "text-orange" : ""}`}>
        {text}
      </span>
      <span aria-live="assertive" className="sr-only">
        {spoken}
      </span>
    </div>
  );
}
