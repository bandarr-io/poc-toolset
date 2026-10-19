// Thin wrapper over the JSON API. Sessions live in an HttpOnly cookie, so there
// is no token to hold in JavaScript -- every request just needs credentials.

export type Role = "elastic_admin" | "elastic_operator" | "elastic_viewer" | "customer_user";

export interface User {
  id: string;
  email: string;
  display_name: string;
  role: Role;
  digest_opt_out?: boolean;
}

export interface POC {
  id: string;
  customer_name: string;
  slug: string;
  status: string;
  universal_pass_fail: string;
  created_at: string;
  is_template: boolean;
  target_close_on: string | null;
}

export interface Insights {
  engagements: number; active: number; closed: number; requirements: number;
  fit_meets: number; demonstrated: number; confirmed: number; rejected: number;
  outcome_pass: number; outcome_fail: number; outcome_unsettled: number;
  avg_days_to_close: number;
  avg_days_to_confirm: number;
  aging_week1: number;
  aging_week2: number;
  aging_month: number;
  aging_stale: number;
  weekly: { week_start: string; demonstrated: number; confirmed: number }[];
  by_priority: { priority: string; total: number; confirmed: number; rejected: number }[];
  sections: { name: string; engagements: number; total: number; confirmed: number; rejected: number }[];
  capabilities: { capability: string; engagements: number; confirmed: number; rejected: number }[];
}

export interface TemplateRow extends POC {
  sections: number;
  requirements: number;
  use_cases: number;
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
  updated_at: string;
}

export interface UseCase {
  id: string;
  ref: string;
  name: string;
  elastic_feature_alignment: string;
  poc_example: string;
  additional_notes: string;
  position: number;
  requirement_ids: string[];
  depth: number;
  updated_at: string;
}

/**
 * The writable half of a use case, and deliberately its own type: the server
 * rejects unknown fields, so echoing a whole UseCase back would send `id`,
 * `depth`, `requirement_ids`, and `updated_at` -- none of which it accepts.
 *
 * An update replaces every field rather than patching, so send them all. The
 * requirements a use case exercises move through setUseCaseRequirements, and
 * `depth` is derived from `ref` server-side.
 */
export interface UseCaseInput {
  ref: string;
  name: string;
  elastic_feature_alignment: string;
  poc_example: string;
  additional_notes: string;
  position: number;
  /** Optimistic-concurrency guard: the updated_at the edit was based on. */
  expected_updated_at?: string;
}

export type Fit = "unknown" | "exceeds" | "meets" | "partial" | "no";
export type Demonstrable = "unknown" | "yes" | "no";
export type Confirmation = "pending" | "confirmed" | "rejected";
export type Priority =
  | "unset" | "low" | "medium" | "medium_high" | "high" | "very_high" | "critical";

export const FIT_OPTIONS: Fit[] = ["unknown", "exceeds", "meets", "partial", "no"];
export const DEMO_OPTIONS: Demonstrable[] = ["unknown", "yes", "no"];
export const PRIORITY_OPTIONS: Priority[] = [
  "unset", "low", "medium", "medium_high", "high", "very_high", "critical",
];

export const LABEL: Record<string, string> = {
  unknown: "—", exceeds: "Exceeds", meets: "Meets", partial: "Partial", no: "No",
  yes: "Yes",
  unset: "—", low: "Low", medium: "Medium", medium_high: "Medium-High",
  high: "High", very_high: "Very High", critical: "Critical",
  pending: "Pending", confirmed: "Confirmed", rejected: "Rejected",
  scheduled: "Scheduled", delivered: "Delivered", cancelled: "Cancelled",
  open: "Open", blocked: "Blocked", done: "Done",
  elastic: "Elastic", customer: "Customer",
  elastic_admin: "Admin", elastic_operator: "Operator",
  elastic_viewer: "Read-only", customer_user: "Customer",
  owner: "Owner", contributor: "Contributor", observer: "Observer",
  signatory: "Signatory", viewer: "Viewer",
};

export function rolePillClass(role: Role | string): string {
  if (role === "elastic_admin") return "pill role role-admin";
  if (role === "elastic_operator") return "pill role role-operator";
  if (role === "elastic_viewer") return "pill role role-observer";
  return "pill role role-customer";
}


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


export type MeetingStatus = "scheduled" | "delivered" | "cancelled";
export type MeetingKind =
  | "demo" | "discovery" | "workshop" | "checkpoint" | "qbr" | "office_hours";
export type ActionStatus = "open" | "blocked" | "done";
export type OwnerSide = "elastic" | "customer";
export type OrgSide = "elastic" | "customer" | "partner";
export type QuestionStatus = "open" | "answered" | "deferred";

export const MEETING_KIND_LABEL: Record<MeetingKind, string> = {
  demo: "Demo",
  discovery: "Discovery",
  workshop: "Workshop",
  checkpoint: "Checkpoint",
  qbr: "Business review",
  office_hours: "Office hours",
};
export const MEETING_KINDS = Object.keys(MEETING_KIND_LABEL) as MeetingKind[];

export const ORG_SIDE_LABEL: Record<OrgSide, string> = {
  elastic: "Elastic",
  customer: "Customer",
  partner: "Partner",
};

/**
 * One person on the engagement's cast list. Attendance is ticked off this
 * roster rather than retyped per meeting, which is what makes recording a
 * recurring session bearable.
 */
export interface Stakeholder {
  id: string;
  name: string;
  email: string;
  role: string;
  org_side: OrgSide;
  team_id: string | null;
  /** Sessions actually held that this person attended. Computed server-side. */
  attended: number;
  updated_at: string;
}

/** The writable half. Absent fields are left alone -- the server patches. */
export interface StakeholderInput {
  name?: string;
  email?: string;
  role?: string;
  org_side?: OrgSide;
  /** Empty string clears the assignment. */
  team_id?: string;
}

/**
 * Somebody in the room. Either a roster reference, which supplies the name,
 * role, and side, or a name typed in for someone who was not on the list.
 * Reads always carry the resolved values; writes send one or the other.
 */
export interface Attendee {
  id: string;
  stakeholder_id: string | null;
  name: string;
  email: string;
  role: string;
  org_side: OrgSide;
}

/**
 * The writable form, and its own type for the reason UseCaseInput is: the
 * server rejects unknown fields, and a fetched Attendee carries an `id` the
 * attendee endpoint does not accept. Use toAttendeeInput rather than passing a
 * read value through.
 */
export interface AttendeeInput {
  stakeholder_id?: string;
  name?: string;
  email?: string;
  role?: string;
  org_side?: OrgSide;
}

/**
 * Narrow a fetched attendee to what may be written back. A roster entry sends
 * only its id, because the server resolves the rest from the roster and would
 * otherwise store a copy that cannot be corrected later.
 */
export function toAttendeeInput(a: Attendee): AttendeeInput {
  return a.stakeholder_id
    ? { stakeholder_id: a.stakeholder_id }
    : { name: a.name, email: a.email, role: a.role, org_side: a.org_side };
}

/** Any session on the engagement. Only kind "demo" stamps demonstrated_on. */
export interface Meeting {
  id: string;
  title: string;
  kind: MeetingKind;
  internal_only: boolean;
  scheduled_for: string | null;
  duration_mins: number;
  status: MeetingStatus;
  location: string;
  notes: string;
  delivered_on: string | null;
  requirement_ids: string[];
  attendees: Attendee[];
  /** len(attendees), computed server-side rather than counted per render. */
  attendee_count: number;
  /** Set when this meeting was generated by a recurring schedule. */
  series_id: string | null;
}

export type Frequency = "daily" | "weekly" | "monthly";

/** ISO weekday numbers, matching the server: 1 = Monday .. 7 = Sunday. */
export const WEEKDAYS: { value: number; short: string }[] = [
  { value: 1, short: "Mon" },
  { value: 2, short: "Tue" },
  { value: 3, short: "Wed" },
  { value: 4, short: "Thu" },
  { value: 5, short: "Fri" },
  { value: 6, short: "Sat" },
  { value: 7, short: "Sun" },
];

/**
 * A repeating meeting. The occurrences are ordinary Meeting rows carrying this
 * id in series_id -- each keeps its own attendees, notes, and status.
 */
export interface MeetingSeries {
  id: string;
  title: string;
  kind: MeetingKind;
  internal_only: boolean;
  location: string;
  duration_mins: number;
  frequency: Frequency;
  step: number;
  weekdays: number[];
  starts_on: string;
  ends_on: string;
  time_of_day: string;
  timezone: string;
  occurrences: number;
  next_at: string | null;
}

export type MeetingSeriesInput = Omit<MeetingSeries, "id" | "occurrences" | "next_at">;

/** Something that needs an answer rather than a demonstration. */
export interface Question {
  id: string;
  question: string;
  context: string;
  answer: string;
  /** Absent entirely for customer_user -- the server drops the field. */
  elastic_only_notes?: string;
  owner_side: OwnerSide;
  status: QuestionStatus;
  due_on: string | null;
  answered_by_name: string;
  answered_at: string | null;
  requirement_id: string | null;
  position: number;
  updated_at: string;
}

export interface ActionItem {
  id: string;
  title: string;
  detail: string;
  owner_side: OwnerSide;
  owner_name: string;
  status: ActionStatus;
  due_on: string | null;
  requirement_id: string | null;
  created_at: string;
}

export interface Sync {
  upcoming_demos: Meeting[];
  recently_delivered: Meeting[];
  overdue_items: ActionItem[];
  open_items: ActionItem[];
  blocked_items: ActionItem[];
  unanswered_questions: Question[];
  awaiting_confirmation: Requirement[];
}


export interface CatalogEntry {
  id: string;
  kind: "requirement" | "use_case" | "question";
  title: string;
  description: string;
  demo_plan: string;
  fit: Fit;
  section_hint: string;
  added_by_name: string;
  times_used: number;
  created_at: string;
}


export interface AdminUser extends User {
  status: "active" | "disabled";
  last_login_at: string | null;
}

export interface OpenInvite {
  id: string;
  email: string;
  role: Role;
  poc_id: string | null;
  expires_at: string | null;
}


export interface PortfolioPOC extends POC {
  total: number;
  confirmed: number;
  rejected: number;
  verdict: Verdict;
  blocked: number;
  overdue: number;
  open_questions: number;
  next_demo: string | null;
  closed_on: string | null;
}


// One quoted line behind a proposed row, from the transcript draft only.
// `verified` is set by the server: the quote really appears in that call.
export interface DraftEvidence {
  call_id: string; call_name?: string; call_date?: string; quote: string; verified: boolean;
}

// A transcript draft runs in the background: started by aiDraftCalls,
// polled with aiDraftCallsJob until it is done or failed.
export interface DraftJob {
  job_id: string;
  status: "running" | "done" | "failed";
  stage: string;
  batches_done: number;
  batches_total: number;
  missing_transcripts: string[] | null;
  proposal?: DraftProposal;
  notice?: string;
  error?: string;
}

export interface DraftProposal {
  sections: {
    name: string;
    requirements: {
      capability: string; description: string; priority: string; key_requirement: boolean;
      evidence?: DraftEvidence[];
    }[];
  }[];
  use_cases?: { name: string; description: string; evidence?: DraftEvidence[] }[];
}

// ---- Twenty CRM. Staff-only; everything is reached through the one
// technicalEvaluation the engagement is linked to.
export interface TwentyEvaluationHit {
  id: string; name: string; evaluation_type: string; opportunity_name: string;
}
export interface TwentyPerson { id: string; name: string; job_title: string; email: string; company: string }
export interface TwentyContext {
  evaluation: {
    id: string; name: string; evaluation_type: string; planned_end_date: string;
    actual_end_date: string; outcome: string; criteria_documented_at: string; criteria_confirmed_at: string;
    opportunity: {
      id: string; name: string; stage: string; close_date: string; amount_micros: number; currency: string;
      ae_owner: string; primary_sa: string; next_step: string; next_step_date: string;
      company_name: string; account_executive: string;
      decision_criteria: string; decision_criteria_strength: string;
    };
  };
  roles: { id: string; role_type: string; influence: string; relationship: string; person: TwentyPerson }[];
  calls: {
    id: string; name: string; date: string; type: string; status: string; has_transcript: boolean;
    transcript_chars: number;
    attendees: { name: string; person_id: string }[];
  }[];
  claims: { id: string; name: string; context: string; status: string; raised_at: string }[];
  signals: { id: string; name: string; area: string; priority: string; status: string }[];
}
export type TwentyKind = "person" | "call" | "claim" | "signal";
export interface TwentyPanelData {
  evaluation_id: string;
  evaluation_name: string;
  context: TwentyContext | null;
  imports: { twenty_kind: TwentyKind; twenty_id: string; local_kind: string; local_id: string }[];
  draft_limit?: number;
  error?: string;
}

export interface AuditRow {
  id: number;
  occurred_at: string;
  actor_email: string;
  poc_id: string;
  action: string;
  entity_type: string;
  detail: Record<string, unknown>;
  ip: string;
}

export interface Signoff {
  id: string;
  report_id: string;
  signer_name: string;
  signer_email: string;
  typed_signature: string;
  note: string;
  created_at: string;
}

export interface ReportMeta {
  id: string;
  generated_by: string;
  verdict: Verdict;
  sha256: string;
  bytes: number;
  created_at: string;
}


export interface ActivityEvent {
  occurred_at: string;
  actor: string;
  action: string;
  entity_type: string;
  detail: Record<string, unknown> | null;
}


export interface Evidence {
  id: string;
  filename: string;
  content_type: string;
  bytes: number;
  sha256: string;
  requirement_id: string | null;
  meeting_id: string | null;
  question_id: string | null;
  uploaded_by: string;
  created_at: string;
}


export interface SearchHit {
  kind: "poc" | "requirement" | "use_case" | "meeting" | "question" | "action";
  poc_id: string;
  poc_name: string;
  title: string;
  sub: string;
}


export interface PocMember {
  user_id: string;
  email: string;
  display_name: string;
  role: Role;
  added_at: string;
  engagement_role: string;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

/** Fired when a session dies mid-use, so the app can return to sign-in
 * cleanly instead of every panel erroring in place. Auth endpoints are exempt:
 * a 401 from login is a wrong password, not an expired session. */
export const UNAUTHORIZED_EVENT = "pocd:unauthorized";

// Fired when an engagement's name changes, so the shell's switcher and rail
// label refetch instead of showing the old name until the next navigation.
export const POC_CHANGED_EVENT = "pocd:poc-changed";

// The build id baked in by Vite. When a response carries a different
// X-Pocd-Build, this bundle predates the server's -- a tab left open across a
// deploy, or a login through a cached shell. One reload fetches the current
// shell (it is served no-cache). sessionStorage guards against a loop if a
// proxy ever mangles the header.
declare const __POCD_BUILD__: string;

function checkBuild(res: Response) {
  const server = res.headers.get("X-Pocd-Build");
  if (!server || typeof __POCD_BUILD__ !== "string" || server === __POCD_BUILD__) return;
  const key = "pocd-reload-" + server;
  try {
    if (sessionStorage.getItem(key)) return;
    sessionStorage.setItem(key, "1");
  } catch {
    return;
  }
  window.location.reload();
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "same-origin",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  checkBuild(res);
  if (res.status === 401 && !path.startsWith("/api/auth/")) {
    window.dispatchEvent(new Event(UNAUTHORIZED_EVENT));
  }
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
const put = <T,>(p: string, b: unknown) => request<T>("PUT", p, b);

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
  createUseCase: (poc: string, uc: Partial<UseCaseInput>) =>
    post<UseCase>(`/api/pocs/${poc}/use-cases`, uc),
  updateUseCase: (poc: string, id: string, uc: UseCaseInput) =>
    patch<UseCase>(`/api/pocs/${poc}/use-cases/${id}`, uc),
  deleteUseCase: (poc: string, id: string) => del(`/api/pocs/${poc}/use-cases/${id}`),
  setUseCaseRequirements: (poc: string, id: string, requirement_ids: string[]) =>
    request<UseCase>("PUT", `/api/pocs/${poc}/use-cases/${id}/requirements`, { requirement_ids }),

  scorecard: (poc: string) => get<Scorecard>(`/api/pocs/${poc}/scorecard`),

  listComments: (poc: string, scope?: { requirementId?: string; questionId?: string }) => {
    const q = new URLSearchParams();
    if (scope?.requirementId) q.set("requirement_id", scope.requirementId);
    if (scope?.questionId) q.set("question_id", scope.questionId);
    const qs = q.toString();
    return get<{ comments: Comment[] }>(`/api/pocs/${poc}/comments${qs ? "?" + qs : ""}`)
      .then((r) => r.comments ?? []);
  },
  addComment: (poc: string, requirement_id: string, body: string, question_id = "") =>
    post<Comment>(`/api/pocs/${poc}/comments`, { requirement_id, question_id, body }),
  deleteComment: (poc: string, id: string) => del(`/api/pocs/${poc}/comments/${id}`),

  listMeetings: (poc: string) =>
    get<{ meetings: Meeting[] }>(`/api/pocs/${poc}/meetings`).then((r) => r.meetings ?? []),
  createMeeting: (poc: string, title: string, kind: MeetingKind) =>
    post<Meeting>(`/api/pocs/${poc}/meetings`, { title, kind }),
  updateMeeting: (poc: string, id: string, body: Partial<Meeting>) =>
    patch<Meeting>(`/api/pocs/${poc}/meetings/${id}`, body),
  deleteMeeting: (poc: string, id: string) => del(`/api/pocs/${poc}/meetings/${id}`),
  listMeetingSeries: (poc: string) =>
    get<{ series: MeetingSeries[] }>(`/api/pocs/${poc}/meeting-series`)
      .then((r) => r.series ?? []),
  createMeetingSeries: (poc: string, body: MeetingSeriesInput) =>
    post<MeetingSeries>(`/api/pocs/${poc}/meeting-series`, body),
  updateMeetingSeries: (poc: string, id: string, body: MeetingSeriesInput) =>
    request<MeetingSeries>("PUT", `/api/pocs/${poc}/meeting-series/${id}`, body),
  deleteMeetingSeries: (poc: string, id: string) =>
    del(`/api/pocs/${poc}/meeting-series/${id}`),

  listStakeholders: (poc: string) =>
    get<{ stakeholders: Stakeholder[] }>(`/api/pocs/${poc}/stakeholders`)
      .then((r) => r.stakeholders ?? []),
  createStakeholder: (poc: string, body: StakeholderInput) =>
    post<Stakeholder>(`/api/pocs/${poc}/stakeholders`, body),
  updateStakeholder: (poc: string, id: string, body: StakeholderInput) =>
    patch<Stakeholder>(`/api/pocs/${poc}/stakeholders/${id}`, body),
  deleteStakeholder: (poc: string, id: string) =>
    del(`/api/pocs/${poc}/stakeholders/${id}`),

  setAttendees: (poc: string, id: string, attendees: AttendeeInput[]) =>
    put<Meeting>(`/api/pocs/${poc}/meetings/${id}/attendees`, { attendees }),

  listQuestions: (poc: string) =>
    get<{ questions: Question[] }>(`/api/pocs/${poc}/questions`).then((r) => r.questions ?? []),
  createQuestion: (poc: string, question: string) =>
    post<Question>(`/api/pocs/${poc}/questions`, { question }),
  updateQuestion: (poc: string, id: string, body: Partial<Question>) =>
    patch<Question>(`/api/pocs/${poc}/questions/${id}`, body),
  // The path a customer may take: the answer and the status, never the question.
  answerQuestion: (poc: string, id: string, answer: string, status: QuestionStatus) =>
    post<Question>(`/api/pocs/${poc}/questions/${id}/answer`, { answer, status }),
  deleteQuestion: (poc: string, id: string) => del(`/api/pocs/${poc}/questions/${id}`),

  listActions: (poc: string) =>
    get<{ action_items: ActionItem[] }>(`/api/pocs/${poc}/action-items`)
      .then((r) => r.action_items ?? []),
  createAction: (poc: string, title: string) =>
    post<ActionItem>(`/api/pocs/${poc}/action-items`, { title }),
  updateAction: (poc: string, id: string, body: Partial<ActionItem>) =>
    patch<ActionItem>(`/api/pocs/${poc}/action-items/${id}`, body),
  deleteAction: (poc: string, id: string) => del(`/api/pocs/${poc}/action-items/${id}`),

  sync: (poc: string) => get<Sync>(`/api/pocs/${poc}/sync`),

  clonePOC: (poc: string, customer_name: string, slug: string) =>
    post<POC>(`/api/pocs/${poc}/clone`, { customer_name, slug }),

  insights: () => get<Insights>("/api/insights"),

  setTarget: (poc: string, target_close_on: string) =>
    put<POC>(`/api/pocs/${poc}/target`, { target_close_on }),

  getOpportunity: (poc: string) =>
    get<{ id: string; name: string }>(`/api/pocs/${poc}/opportunity`),
  setOpportunity: (poc: string, id: string, name: string) =>
    put<{ id: string; name: string }>(`/api/pocs/${poc}/opportunity`, { id, name }),

  listTemplates: () => get<TemplateRow[]>("/api/templates").then((r) => r ?? []),
  createTemplate: (name: string, slug: string) =>
    post<POC>("/api/templates", { name, slug }),
  saveAsTemplate: (poc: string, name: string, slug: string) =>
    post<POC>(`/api/pocs/${poc}/save-as-template`, { name, slug }),

  listCatalog: (kind?: string) =>
    get<{ entries: CatalogEntry[] }>("/api/catalog" + (kind ? `?kind=${kind}` : ""))
      .then((r) => r.entries ?? []),
  addRequirementToCatalog: (poc: string, requirement_id: string) =>
    post<CatalogEntry>(`/api/pocs/${poc}/catalog-add`, { kind: "requirement", requirement_id }),
  addUseCaseToCatalog: (poc: string, use_case_id: string) =>
    post<CatalogEntry>(`/api/pocs/${poc}/catalog-add`, { kind: "use_case", use_case_id }),
  addQuestionToCatalog: (poc: string, question_id: string) =>
    post<CatalogEntry>(`/api/pocs/${poc}/catalog-add`, { kind: "question", question_id }),
  insertFromCatalog: (poc: string, entry_id: string, section_id?: string) =>
    post<void>(`/api/pocs/${poc}/catalog-insert`, { entry_id, section_id: section_id ?? "" }),
  deleteCatalogEntry: (id: string) => del(`/api/catalog/${id}`),

  listUsers: () => get<{ users: AdminUser[] }>("/api/users").then((r) => r.users ?? []),
  setUserRole: (id: string, role: Role) =>
    patch<AdminUser>(`/api/users/${id}`, { role }),
  setUserStatus: (id: string, status: "active" | "disabled") =>
    patch<AdminUser>(`/api/users/${id}`, { status }),
  createReset: (id: string) =>
    post<{ token: string; path: string; expires_in: string }>(`/api/users/${id}/reset`),
  consumeReset: (token: string, password: string) =>
    post<{ status: string; email: string }>("/api/auth/reset", { token, password }),
  changePassword: (current: string, newPassword: string) =>
    post<{ status: string }>("/api/auth/password", { current, new: newPassword }),
  listInvites: () => get<{ invites: OpenInvite[] }>("/api/invites").then((r) => r.invites ?? []),
  revokeInvite: (id: string) => del(`/api/invites/${id}`),

  portfolio: () => get<{ pocs: PortfolioPOC[] }>("/api/portfolio").then((r) => r.pocs ?? []),
  setPOCStatus: (id: string, status: string) => patch<POC>(`/api/pocs/${id}`, { status }),
  renamePOC: (id: string, customer_name: string) =>
    patch<POC>(`/api/pocs/${id}`, { customer_name }).then((p) => {
      window.dispatchEvent(new Event(POC_CHANGED_EVENT));
      return p;
    }),

  setMemberRole: (poc: string, userId: string, engagement_role: string) =>
    put<{ engagement_role: string }>(`/api/pocs/${poc}/members/${userId}/role`, { engagement_role }),

  setDigestPref: (opt_out: boolean) =>
    put<{ opt_out: boolean }>("/api/me/digest", { opt_out }),

  sendDigestNow: (poc: string) =>
    post<{ sent_to: string }>(`/api/pocs/${poc}/digest/send`),
  forgotPassword: (email: string) =>
    post<{ status: string }>("/api/auth/forgot", { email }),

  aiStatus: () => get<{ enabled: boolean }>("/api/ai/status"),
  aiDraft: (poc: string, text: string) => post<DraftProposal>(`/api/pocs/${poc}/ai/draft`, { text }),
  aiDraftFile: async (poc: string, file: File): Promise<DraftProposal> => {
    const fd = new FormData();
    fd.append("file", file);
    const res = await fetch(`/api/pocs/${poc}/ai/draft-file`, {
      method: "POST", credentials: "same-origin", body: fd,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new ApiError(res.status, data.error ?? `request failed (${res.status})`);
    return data as DraftProposal;
  },
  aiBrief: (poc: string) => post<{ brief: string }>(`/api/pocs/${poc}/ai/brief`),
  aiDraftCalls: (poc: string, call_ids: string[]) =>
    post<DraftJob>(`/api/pocs/${poc}/ai/draft-calls`, { call_ids }),
  aiDraftCallsJob: (poc: string, job: string) =>
    get<DraftJob>(`/api/pocs/${poc}/ai/draft-calls/${job}`),

  twentyStatus: () => get<{ enabled: boolean }>("/api/twenty/status"),
  searchTwenty: (q: string) =>
    get<{ evaluations: TwentyEvaluationHit[] }>(`/api/twenty/evaluations?q=${encodeURIComponent(q)}`)
      .then((r) => r.evaluations ?? []),
  getTwenty: (poc: string) => get<TwentyPanelData>(`/api/pocs/${poc}/twenty`),
  setTwenty: (poc: string, evaluation_id: string) =>
    put<{ evaluation_id: string; evaluation_name: string }>(`/api/pocs/${poc}/twenty`, { evaluation_id }),
  importTwenty: (poc: string, kind: TwentyKind, twenty_id: string, section_id?: string) =>
    post<{ id: string }>(`/api/pocs/${poc}/twenty/import`, { kind, twenty_id, section_id: section_id ?? "" }),
  importAllTwenty: (poc: string, kind: TwentyKind, section_id?: string) =>
    post<{ added: number; skipped: number; failed: { name: string; error: string }[] }>(
      `/api/pocs/${poc}/twenty/import-all`, { kind, section_id: section_id ?? "" }),

  requirementHistory: (poc: string, req: string) =>
    get<{ events: AuditRow[] }>(`/api/pocs/${poc}/requirements/${req}/history`)
      .then((r) => r.events ?? []),
  listAudit: (q: string, before?: number) =>
    get<{ events: AuditRow[] }>(
      `/api/audit?q=${encodeURIComponent(q)}` + (before ? `&before=${before}` : ""),
    ).then((r) => r.events ?? []),

  listSignoffs: (poc: string) =>
    get<{ signoffs: Signoff[] }>(`/api/pocs/${poc}/signoffs`).then((r) => r.signoffs ?? []),
  signReport: (poc: string, report_id: string, typed_signature: string, note: string) =>
    post<Signoff>(`/api/pocs/${poc}/signoffs`, { report_id, typed_signature, note }),

  archiveReport: (poc: string) => post<ReportMeta>(`/api/pocs/${poc}/reports`),
  listReports: (poc: string) =>
    get<{ reports: ReportMeta[] }>(`/api/pocs/${poc}/reports`).then((r) => r.reports ?? []),

  activity: (poc: string, days = 7) =>
    get<{ events: ActivityEvent[] }>(`/api/pocs/${poc}/activity?days=${days}`)
      .then((r) => r.events ?? []),

  listEvidence: (poc: string, opts?: { requirementId?: string; meetingId?: string; questionId?: string }) => {
    const q = new URLSearchParams();
    if (opts?.requirementId) q.set("requirement_id", opts.requirementId);
    if (opts?.meetingId) q.set("meeting_id", opts.meetingId);
    if (opts?.questionId) q.set("question_id", opts.questionId);
    const qs = q.toString();
    return get<{ evidence: Evidence[] }>(`/api/pocs/${poc}/evidence${qs ? "?" + qs : ""}`)
      .then((r) => r.evidence ?? []);
  },
  uploadEvidence: async (poc: string, file: File, opts?: { requirementId?: string; meetingId?: string; questionId?: string }) => {
    const form = new FormData();
    form.append("file", file);
    if (opts?.requirementId) form.append("requirement_id", opts.requirementId);
    if (opts?.meetingId) form.append("meeting_id", opts.meetingId);
    if (opts?.questionId) form.append("question_id", opts.questionId);
    const res = await fetch(`/api/pocs/${poc}/evidence`, {
      method: "POST", credentials: "same-origin", body: form,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new ApiError(res.status, data.error ?? `upload failed (${res.status})`);
    return data as Evidence;
  },
  deleteEvidence: (poc: string, id: string) => del(`/api/pocs/${poc}/evidence/${id}`),

  authMethods: () =>
    get<{ password: boolean; google: boolean }>("/api/auth/methods"),

  search: (q: string) =>
    get<{ hits: SearchHit[] }>(`/api/search?q=${encodeURIComponent(q)}`).then((r) => r.hits ?? []),

  listMembers: (poc: string) =>
    get<{ members: PocMember[] }>(`/api/pocs/${poc}/members`).then((r) => r.members ?? []),
  addMember: (poc: string, user_id: string) => post<void>(`/api/pocs/${poc}/members`, { user_id }),
  removeMember: (poc: string, userId: string) => del(`/api/pocs/${poc}/members/${userId}`),
  staffDirectory: () => get<{ staff: User[] }>("/api/staff").then((r) => r.staff ?? []),
  deletePOC: (poc: string) => del(`/api/pocs/${poc}`),

  invite: (email: string, role: Role, poc_id?: string) =>
    post<{ id: string }>("/api/invites", { email, role, poc_id: poc_id ?? "" }),
};

// Staff for visibility purposes: sees internal notes and the shared pages.
export const isElastic = (u: User) =>
  u.role === "elastic_admin" || u.role === "elastic_operator" || u.role === "elastic_viewer";

// May create or change engagement content at all. Read-only staff cannot, so
// authoring controls key off this rather than isElastic.
export const canAuthor = (u: User) =>
  u.role === "elastic_admin" || u.role === "elastic_operator";
