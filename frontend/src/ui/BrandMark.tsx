/** A folded register with a check in the spine. The adjacent wordmark names the app. */
export function BrandMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 40 40" fill="none" aria-hidden="true" className={className}>
      <rect width="40" height="40" rx="12" fill="#76ead0" />
      <path d="M7 10.5 18.5 15v17L7 27.5z" fill="#087667" />
      <path d="M21.5 15 33 10.5v17L21.5 32z" fill="#10263a" />
      <path d="m12 7 8 3.2L28 7" stroke="#10263a" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
      <path d="m13 20 5 5 10-10" stroke="#fff" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}
