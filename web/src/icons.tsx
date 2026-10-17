/**
 * Geometric, minimal, monochrome line icons per the design reference: 16px,
 * 1.5px stroke, currentColor so they inherit the nav's ash/bone states.
 */

const base = {
  width: 16, height: 16, viewBox: "0 0 16 16", fill: "none",
  stroke: "currentColor", strokeWidth: 1.5,
  strokeLinecap: "round" as const, strokeLinejoin: "round" as const,
  "aria-hidden": true,
};

export const icons = {
  engagements: (
    <svg {...base}>
      <rect x="2" y="2" width="5" height="5" rx="1" />
      <rect x="9" y="2" width="5" height="5" rx="1" />
      <rect x="2" y="9" width="5" height="5" rx="1" />
      <rect x="9" y="9" width="5" height="5" rx="1" />
    </svg>
  ),
  scorecard: (
    <svg {...base}>
      <path d="M2.5 13.5v-4" />
      <path d="M6.2 13.5v-7" />
      <path d="M9.8 13.5v-10" />
      <path d="M13.5 13.5v-5.5" />
    </svg>
  ),
  sync: (
    <svg {...base}>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M8 5v3.2l2.2 1.3" />
    </svg>
  ),
  requirements: (
    <svg {...base}>
      <path d="M2.5 4l1 1 2-2" />
      <path d="M8 4.5h5.5" />
      <path d="M2.5 8.5l1 1 2-2" />
      <path d="M8 9h5.5" />
      <path d="M8 13.5h5.5" />
      <path d="M3 12.5h1.5" />
    </svg>
  ),
  run: (
    <svg {...base}>
      <circle cx="8" cy="8" r="5.5" />
      <path d="M6.5 5.8l3.5 2.2-3.5 2.2z" />
    </svg>
  ),
  sections: (
    <svg {...base}>
      <rect x="2.5" y="2.5" width="11" height="3.2" rx="1" />
      <rect x="2.5" y="8" width="11" height="5.5" rx="1" />
    </svg>
  ),
  teams: (
    <svg {...base}>
      <circle cx="5.5" cy="5.5" r="2.2" />
      <path d="M1.8 13.2c0-2 1.6-3.4 3.7-3.4s3.7 1.4 3.7 3.4" />
      <circle cx="11.5" cy="5" r="1.8" />
      <path d="M10.8 9.6c2 0 3.4 1.3 3.4 3.1" />
    </svg>
  ),
  usecases: (
    <svg {...base}>
      <path d="M8 3.5c-1.3-1-3.4-1.2-5.5-.8v9.6c2.1-.4 4.2-.2 5.5.8 1.3-1 3.4-1.2 5.5-.8V2.7c-2.1-.4-4.2-.2-5.5.8z" />
      <path d="M8 3.5v10" />
    </svg>
  ),
  library: (
    <svg {...base}>
      <rect x="2" y="2.5" width="12" height="3.5" rx="1" />
      <path d="M3.2 6v6.5A1.3 1.3 0 0 0 4.5 14h7a1.3 1.3 0 0 0 1.3-1.5V6" />
      <path d="M6.5 9h3" />
    </svg>
  ),
  timeline: (
    <svg {...base}>
      <path d="M2.5 4.2h6" strokeWidth="2.2" />
      <path d="M5.5 8h7.5" strokeWidth="2.2" />
      <path d="M2.5 11.8h5" strokeWidth="2.2" />
    </svg>
  ),
  templates: (
    <svg {...base}>
      <rect x="5.5" y="5.5" width="8" height="8" rx="1.5" />
      <path d="M3 10.5V4.5A1.5 1.5 0 0 1 4.5 3h6" />
    </svg>
  ),
  insights: (
    <svg {...base}>
      <path d="M2.5 13.5h11" />
      <path d="M4.5 13.5V9" /><path d="M8 13.5V5" /><path d="M11.5 13.5V7.5" />
    </svg>
  ),
  more: (
    <svg {...base}>
      <circle cx="3.5" cy="8" r="1.2" fill="currentColor" stroke="none" />
      <circle cx="8" cy="8" r="1.2" fill="currentColor" stroke="none" />
      <circle cx="12.5" cy="8" r="1.2" fill="currentColor" stroke="none" />
    </svg>
  ),
  admin: (
    <svg {...base}>
      <circle cx="8" cy="5.5" r="2.4" />
      <path d="M3.2 13.5c0-2.4 2-4.1 4.8-4.1s4.8 1.7 4.8 4.1" />
      <path d="M11.4 3.4l.5 1.1 1.2.2-.9.9.2 1.2-1-.6" />
    </svg>
  ),
  access: (
    <svg {...base}>
      <circle cx="5.5" cy="8" r="3" />
      <path d="M8.5 8h5" />
      <path d="M11 8v2.5" />
      <path d="M13.5 8v2" />
    </svg>
  ),
  guide: (
    <svg {...base}>
      <circle cx="8" cy="8" r="5.8" />
      <path d="M6.2 6.2a1.9 1.9 0 0 1 3.7.6c0 1.2-1.9 1.4-1.9 2.5" />
      <path d="M8 11.6h.01" />
    </svg>
  ),
  questions: (
    <svg {...base}>
      <path d="M2.5 3.5h11v7h-6l-3 2.5v-2.5h-2z" />
      <path d="M6.6 6.2a1.5 1.5 0 0 1 2.9.5c0 1-1.5 1.1-1.5 2" />
    </svg>
  ),
  // A database cylinder: the CRM the engagement draws its deal context from.
  crm: (
    <svg {...base}>
      <ellipse cx="8" cy="3.8" rx="5" ry="1.8" />
      <path d="M3 3.8v8.4c0 1 2.2 1.8 5 1.8s5-.8 5-1.8V3.8" />
      <path d="M3 8c0 1 2.2 1.8 5 1.8S13 9 13 8" />
    </svg>
  ),
  people: (
    <svg {...base}>
      <circle cx="6" cy="5.5" r="2.5" />
      <path d="M1.5 13.5c0-2.5 2-4 4.5-4s4.5 1.5 4.5 4" />
      <path d="M11 3.4a2.4 2.4 0 0 1 0 4.7" />
      <path d="M12.4 9.9c1.3.5 2.1 1.7 2.1 3.6" />
    </svg>
  ),
} as const;

export type IconName = keyof typeof icons;
