import type { ReactNode } from 'react'

/** A line icon on a 24 px grid. Always decorative: the text next to it carries the meaning. */
export const Icon = ({ children }: { children: ReactNode }) => (
  <svg className="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.25" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{children}</svg>
)
