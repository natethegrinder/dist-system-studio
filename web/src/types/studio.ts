export interface LessonSummary {
  id: string;
  title: string;
  durationMinutes: number;
  isSummary: boolean;
  simulatorId?: string;
  simulatorPreset?: string;
  labId?: string;
  paperRef?: string;
}

export interface ModuleManifest {
  id: string;
  title: string;
  lessons: LessonSummary[];
}

export interface PhaseManifest {
  id: string;
  number: number;
  title: string;
  shortTitle: string;
  description: string;
  estimatedMinutes: number;
  modules: ModuleManifest[];
}

export interface CourseManifest {
  courseTitle: string;
  subtitle: string;
  version: string;
  estimatedTotalMinutes: number;
  phases: PhaseManifest[];
}

export interface QuizQuestion {
  id: string;
  question: string;
  options: string[];
  answerIndex: number;
  explanation: string;
}

export interface BridgeCard {
  domain: 'kubernetes' | 'llm-inference' | 'cloud-storage' | string;
  title: string;
  systems: string;
  coreMapping: string;
  keyTakeaways: string[];
}

export interface ReadingLink {
  title: string;
  venue?: string;
  url: string;
  category?: 'mit-paper' | 'mit-lecture' | 'production' | string;
}

export interface LessonMeta {
  readings?: ReadingLink[];
  invariants: string[];
  bridgeCards: BridgeCard[];
  quiz: QuizQuestion[];
}

export interface LessonDetail {
  phaseId: string;
  phaseTitle: string;
  moduleTitle: string;
  summary: LessonSummary;
  conceptMdx: string;
  bridgeMdx: string;
  meta: LessonMeta;
  prevLessonRoute?: string;
  nextLessonRoute?: string;
}

export interface LessonProgress {
  lessonId: string;
  phaseId: string;
  completed: boolean;
  quizScore: number;
  quizTotal: number;
  lastTab: string;
  lastVisitedAt?: string;
  updatedAt?: string;
}

export interface LessonNote {
  lessonId: string;
  content: string;
  updatedAt?: string;
}

export interface LabTask {
  id: string;
  testName: string;
  title: string;
  hint: string;
}

export interface LabMeta {
  id: string;
  phaseId: string;
  lessonId: string;
  title: string;
  difficulty: string;
  estimatedMinutes: number;
  description: string;
  editableFiles: string[];
  readOnlyFiles: string[];
  tasks: LabTask[];
}

export interface WorkspaceState {
  meta: LabMeta;
  workspacePath: string;
  files: Record<string, string>;
  readOnlyFiles: Record<string, string>;
}

export interface WorkspaceSnapshot {
  id: number;
  labId: string;
  label: string;
  files: Record<string, string>;
  createdAt: string;
}

export interface TestRunRecord {
  id: number;
  labId: string;
  passed: boolean;
  raceEnabled: boolean;
  dropRate: number;
  delayMs: number;
  partitionSpec: string;
  durationMs: number;
  traceCount: number;
  createdAt: string;
}

export interface TraceEvent {
  seq: number;
  ts_ms: number;
  type: string;
  src?: string;
  dst?: string;
  rpc?: string;
  term?: number;
  msg_id?: string;
  status?: string;
  summary?: string;
  payload?: Record<string, unknown>;
}

export interface TestStatusEvent {
  testName: string;
  status: 'running' | 'pass' | 'fail';
  duration?: string;
}

export interface DaemonHealth {
  status: string;
  service: string;
  goVersion: string;
  curriculumRoot: string;
  dbPath: string;
  timestamp: string;
}

export interface AgyModelOption {
  id: string;
  label: string;
}

export interface AgyStatus {
  available: boolean;
  binaryPath?: string;
  error?: string;
  models: AgyModelOption[];
}

export type AgentId = 'agy' | 'codex';
export type AgentsStatus = Record<AgentId, AgyStatus>;

export interface AgySession {
  id: string;
  agent: AgentId;
  agyConversationId: string;
  title: string;
  lessonId: string;
  model: string;
  effort: string;
  createdAt: string;
  updatedAt: string;
}

export interface AgyToolEvent {
  toolName: string;
  state: string;
}

export interface AgyMessage {
  id: number;
  sessionId: string;
  role: 'user' | 'assistant';
  content: string;
  toolsJson?: string;
  durationMs?: number;
  tokensTotal?: number;
  createdAt: string;
}
