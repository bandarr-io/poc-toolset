// Thin wrapper over the JSON API. Sessions live in an HttpOnly cookie, so there
// is no token to hold in JavaScript -- every request just needs credentials.

export type Role = "elastic_admin" | "elastic_operator" | "customer_user";

export interface User {
  id: string;
  email: string;
  display_name: string;
  role: Role;
}

export interface POC {
  id: string;
  customer_name: string;
  slug: string;
  status: string;
  universal_pass_fail: string;
  created_at: string;
}

export interface Team {
  id: string;
  code: string;
  name: string;
  primary_focus: string;
  position: number;
}

export interface Section {
  id: string;
  name: string;
  position: number;
}

export interface Requirement {
  id: string;
  section_id: string;
  capability: string;
  description: string;
  /** Absent entirely for customer_user -- the server drops the field. */
  elastic_only_notes?: string;
  fit: Fit;
  demonstrable: Demonstrable;
  demo_plan: string;
  demonstrated_on: string | null;
  reviewed_internal: boolean;
  customer_confirmation: Confirmation;
  confirmed_at: string | null;
  priority: Priority;
  is_universal: boolean;
  position: number;
  team_codes: string[];
}

export interface UseCase {
  id: string;
  ref: string;
  name: string;
  elastic_feature_alignment: string;
  poc_example: string;
  additional_notes: string;
  position: number;
}

export type Fit = "unknown" | "meets" | "partial" | "no";
export type Demonstrable = "unknown" | "yes" | "no";
export type Confirmation = "pending" | "confirmed" | "rejected";
export type Priority =
  | "unset" | "low" | "medium" | "medium_high" | "high" | "very_high" | "critical";

export const FIT_OPTIONS: Fit[] = ["unknown", "meets", "partial", "no"];
export const DEMO_OPTIONS: Demonstrable[] = ["unknown", "yes", "no"];
export const PRIORITY_OPTIONS: Priority[] = [
  "unset", "low", "medium", "medium_high", "high", "very_high", "critical",
];

export const LABEL: Record<string, string> = {
  unknown: "—", meets: "Meets", partial: "Partial", no: "No",
  yes: "Yes",
  unset: "—", low: "Low", medium: "Medium", medium_high: "Medium-High",
  high: "High", very_high: "Very High", critical: "Critical",
  pending: "Pending", confirmed: "Confirmed", rejected: "Rejected",
  elastic_admin: "Admin", elastic_operator: "Operator", customer_user: "Customer",
};


export interface SectionScore {
  section_id: string;
  name: string;
  position: number;
  total: number;
  fit_meets: number;
  demonstrated: number;
  confirmed: number;
  rejected: number;
  reviewed: number;
}

export interface TeamScore {
  code: string;
  name: string;
  total: number;
  confirmed: number;
}

export type Verdict = "pass" | "fail" | "pending" | "undefined";

export interface Scorecard {
  totals: {
    requirements: number; fit_meets: number; demonstrated: number;
    confirmed: number; rejected: number; reviewed: number;
  };
  universal: { total: number; confirmed: number; demonstrated: number; verdict: Verdict };
  sections: SectionScore[];
  by_priority: Record<string, number>;
  by_team: TeamScore[];
}

export interface Comment {
  id: string;
  requirement_id: string | null;
  author_id: string | null;
  author_name: string;
  author_email: string;
  body: string;
  created_at: string;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) throw new ApiError(res.status, data.error ?? `request failed (${res.status})`);
  return data as T;
}

const get = <T,>(p: string) => request<T>("GET", p);
const post = <T,>(p: string, b?: unknown) => request<T>("POST", p, b);
const patch = <T,>(p: string, b: unknown) => request<T>("PATCH", p, b);
const del = (p: string) => request<void>("DELETE", p);

export const api = {
  me: () => get<User>("/api/auth/me"),
  login: (email: string, password: string) =>
    post<User>("/api/auth/login", { email, password }),
  register: (email: string, password: string, display_name: string) =>
    post<User>("/api/auth/register", { email, password, display_name }),
  logout: () => post<void>("/api/auth/logout"),

  listPOCs: () => get<{ pocs: POC[] }>("/api/pocs").then((r) => r.pocs ?? []),
  createPOC: (customer_name: string, slug: string) =>
    post<POC>("/api/pocs", { customer_name, slug }),
  getPOC: (id: string) => get<POC>(`/api/pocs/${id}`),

  listTeams: (poc: string) =>
    get<{ teams: Team[] }>(`/api/pocs/${poc}/teams`).then((r) => r.teams ?? []),
  createTeam: (poc: string, t: Partial<Team>) => post<Team>(`/api/pocs/${poc}/teams`, t),
  updateTeam: (poc: string, id: string, t: Partial<Team>) =>
    patch<Team>(`/api/pocs/${poc}/teams/${id}`, t),
  deleteTeam: (poc: string, id: string) => del(`/api/pocs/${poc}/teams/${id}`),

  listSections: (poc: string) =>
    get<{ sections: Section[] }>(`/api/pocs/${poc}/sections`).then((r) => r.sections ?? []),
  createSection: (poc: string, name: string, position: number) =>
    post<Section>(`/api/pocs/${poc}/sections`, { name, position }),
  updateSection: (poc: string, id: string, s: Partial<Section>) =>
    patch<Section>(`/api/pocs/${poc}/sections/${id}`, s),
  deleteSection: (poc: string, id: string) => del(`/api/pocs/${poc}/sections/${id}`),

  listRequirements: (poc: string) =>
    get<{ requirements: Requirement[] }>(`/api/pocs/${poc}/requirements`)
      .then((r) => r.requirements ?? []),
  createRequirement: (poc: string, section_id: string, capability: string) =>
    post<Requirement>(`/api/pocs/${poc}/requirements`, { section_id, capability }),
  updateRequirement: (poc: string, id: string, patchBody: Partial<Requirement>) =>
    patch<Requirement>(`/api/pocs/${poc}/requirements/${id}`, patchBody),
  deleteRequirement: (poc: string, id: string) => del(`/api/pocs/${poc}/requirements/${id}`),
  confirmRequirement: (poc: string, id: string, confirmation: Confirmation) =>
    post<Requirement>(`/api/pocs/${poc}/requirements/${id}/confirm`, { confirmation }),

  listUseCases: (poc: string) =>
    get<{ use_cases: UseCase[] }>(`/api/pocs/${poc}/use-cases`).then((r) => r.use_cases ?? []),
  createUseCase: (poc: string, uc: Partial<UseCase>) =>
    post<UseCase>(`/api/pocs/${poc}/use-cases`, uc),
  updateUseCase: (poc: string, id: string, uc: Partial<UseCase>) =>
    patch<UseCase>(`/api/pocs/${poc}/use-cases/${id}`, uc),
  deleteUseCase: (poc: string, id: string) => del(`/api/pocs/${poc}/use-cases/${id}`),

  scorecard: (poc: string) => get<Scorecard>(`/api/pocs/${poc}/scorecard`),

  listComments: (poc: string, requirementId?: string) =>
    get<{ comments: Comment[] }>(
      `/api/pocs/${poc}/comments` + (requirementId ? `?requirement_id=${requirementId}` : ""),
    ).then((r) => r.comments ?? []),
  addComment: (poc: string, requirement_id: string, body: string) =>
    post<Comment>(`/api/pocs/${poc}/comments`, { requirement_id, body }),
  deleteComment: (poc: string, id: string) => del(`/api/pocs/${poc}/comments/${id}`),

  invite: (email: string, role: Role, poc_id?: string) =>
    post<{ id: string }>("/api/invites", { email, role, poc_id: poc_id ?? "" }),
};

export const isElastic = (u: User) =>
  u.role === "elastic_admin" || u.role === "elastic_operator";
