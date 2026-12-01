/**
 * Sutrava's mark: a needle drawn on the diagonal with one brass thread running
 * through its eye and looping into an S, beside the wordmark in Newsreader.
 * Fictional brand; drawn here, no asset.
 */
export function Mark({ size = 28 }: { size?: number }) {
  return (
    <svg className="logo-mark" width={size} height={size} viewBox="0 0 32 32" aria-hidden focusable="false">
      <rect width="32" height="32" rx="8" fill="var(--brand)" />
      {/* the needle */}
      <path d="M22.6 6.2 9.4 25.8" stroke="#e9e4da" strokeWidth="1.7" strokeLinecap="round" />
      <ellipse cx="21.7" cy="7.6" rx="0.75" ry="1.6" transform="rotate(34 21.7 7.6)" fill="var(--brand)" stroke="#e9e4da" strokeWidth="0.9" />
      {/* the thread, an S through the eye */}
      <path
        d="M21.7 7.6c-3.6-1.9-9.4-.6-9.6 3.1-.2 3.4 8.6 3.3 8.5 7.4-.1 4-6.6 5.2-10.4 2.7"
        fill="none"
        stroke="var(--brass)"
        strokeWidth="1.9"
        strokeLinecap="round"
      />
    </svg>
  );
}

export function Logo({ size = 28 }: { size?: number }) {
  return (
    <span className="logo">
      <Mark size={size} />
      <span className="logo-word">Sutrava</span>
    </span>
  );
}
