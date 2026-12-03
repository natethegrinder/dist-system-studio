import type {
  AgyMessage,
  AgySession,
  AgyStatus,
  AgentsStatus,
  AgentId,
  AgyToolEvent,
  CourseManifest,
  DaemonHealth,
  LessonDetail,
  LessonNote,
  LessonProgress,
  TestRunRecord,
  TestStatusEvent,
  TraceEvent,
  WorkspaceSnapshot,
  WorkspaceState,
} from '@/types/studio';

export const DAEMON_HTTP_URL =
  process.env.NEXT_PUBLIC_DAEMON_URL || 'http://localhost:8080';

export const DAEMON_WS_URL = DAEMON_HTTP_URL.replace(/^http/, 'ws');

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${DAEMON_HTTP_URL}${path}`, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
    cache: 'no-store',
  });
  if (!res.ok) {
    let errMsg = `HTTP ${res.status}`;
    try {
      const errBody = await res.json();
      if (errBody?.error) errMsg = errBody.error;
    } catch {
      // ignore json parse error
    }
    throw new Error(errMsg);
  }
  return res.json() as Promise<T>;
}

export async function fetchDaemonHealth(): Promise<DaemonHealth> {
  return requestJSON<DaemonHealth>('/api/health');
}

export async function fetchCurriculumBundle(): Promise<{
  manifest: CourseManifest;
  progress: LessonProgress[];
  lastVisited: LessonProgress | null;
  recentTestRuns: TestRunRecord[];
}> {
  return requestJSON('/api/curriculum');
}

export async function fetchLessonBundle(
  phaseId: string,
  lessonId: string
): Promise<{
  lesson: LessonDetail;
  note: LessonNote;
}> {
  return requestJSON(`/api/lessons/${phaseId}/${lessonId}`);
}

export async function saveLessonProgress(
  payload: LessonProgress
): Promise<LessonProgress> {
  return requestJSON<LessonProgress>('/api/progress', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function saveLessonNote(
  lessonId: string,
  content: string
): Promise<LessonNote> {
  return requestJSON<LessonNote>(`/api/notes/${lessonId}`, {
    method: 'PUT',
    body: JSON.stringify({ content }),
  });
}

export async function fetchWorkspaceBundle(labId: string): Promise<{
  workspace: WorkspaceState;
  snapshots: WorkspaceSnapshot[];
  testRuns: TestRunRecord[];
}> {
  return requestJSON(`/api/workspace/${labId}`);
}

export async function saveWorkspaceFiles(
  labId: string,
  files: Record<string, string>
): Promise<{ workspace: WorkspaceState }> {
  return requestJSON(`/api/workspace/${labId}`, {
    method: 'PUT',
    body: JSON.stringify({ files }),
  });
}

export async function resetWorkspace(
  labId: string
): Promise<{ workspace: WorkspaceState }> {
  return requestJSON(`/api/workspace/${labId}/reset`, {
    method: 'POST',
  });
}

export async function createWorkspaceSnapshot(
  labId: string,
  label: string,
  files: Record<string, string>
): Promise<WorkspaceSnapshot> {
  return requestJSON(`/api/workspace/${labId}/snapshot`, {
    method: 'POST',
    body: JSON.stringify({ label, files }),
  });
}

export async function fetchSolutionFiles(labId: string): Promise<{
  labId: string;
  files: Record<string, string>;
}> {
  return requestJSON(`/api/workspace/${labId}/solution`);
}

// ==================== Local `agy` AI Mode Plugin APIs ====================

export async function fetchAgyStatus(): Promise<AgyStatus> {
  return requestJSON<AgyStatus>('/api/agy/status');
}

export async function fetchAgentsStatus(): Promise<AgentsStatus> {
  return requestJSON<AgentsStatus>('/api/agents/status');
}

export async function fetchAgySessions(
  lessonId?: string
): Promise<{ sessions: AgySession[] }> {
  const qs = lessonId ? `?lessonId=${encodeURIComponent(lessonId)}` : '';
  return requestJSON(`/api/agy/sessions${qs}`);
}

export async function createAgySession(payload: {
  agent?: AgentId;
  title?: string;
  lessonId?: string;
  model?: string;
  effort?: string;
}): Promise<{ session: AgySession; messages: AgyMessage[] }> {
  return requestJSON('/api/agy/sessions', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export async function fetchAgySessionDetail(
  sessionId: string
): Promise<{ session: AgySession; messages: AgyMessage[] }> {
  return requestJSON(`/api/agy/sessions/${sessionId}`);
}

export async function deleteAgySession(sessionId: string): Promise<void> {
  await requestJSON(`/api/agy/sessions/${sessionId}`, { method: 'DELETE' });
}

export interface AgyChatWSConfig {
  sessionId: string;
  prompt: string;
  contextNote?: string;
  model?: string;
  effort?: string;
  labId?: string;
  onUserSaved?: (msg: AgyMessage) => void;
  onInit?: (agyConvId: string) => void;
  onDelta: (delta: string) => void;
  onTool?: (tool: AgyToolEvent) => void;
  onComplete: (payload: {
    agyConversationId: string;
    message: AgyMessage;
    durationMs: number;
    totalTokens: number;
  }) => void;
  onError: (errMsg: string) => void;
}

export function startAgyChatWebSocket(cfg: AgyChatWSConfig): WebSocket {
  const ws = new WebSocket(`${DAEMON_WS_URL}/ws/agy/chat/${cfg.sessionId}`);

  ws.onopen = () => {
    ws.send(
      JSON.stringify({
        prompt: cfg.prompt,
        contextNote: cfg.contextNote || '',
        model: cfg.model || '',
        effort: cfg.effort || '',
        labId: cfg.labId || '',
      })
    );
  };

  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data);
      switch (msg.type) {
        case 'user_saved':
          if (msg.message && cfg.onUserSaved) cfg.onUserSaved(msg.message);
          break;
        case 'init':
          if (msg.agyConversationId && cfg.onInit) {
            cfg.onInit(msg.agyConversationId);
          }
          break;
        case 'delta':
          if (msg.delta) cfg.onDelta(String(msg.delta));
          break;
        case 'tool':
          if (msg.tool && cfg.onTool) cfg.onTool(msg.tool as AgyToolEvent);
          break;
        case 'complete':
          cfg.onComplete({
            agyConversationId: String(msg.agyConversationId || ''),
            message: msg.message as AgyMessage,
            durationMs: Number(msg.durationMs ?? 0),
            totalTokens: Number(msg.totalTokens ?? 0),
          });
          break;
        case 'error':
          cfg.onError(msg.message || 'agy execution failed');
          break;
      }
    } catch {
      // ignore malformed frame
    }
  };

  ws.onerror = () => {
    cfg.onError('WebSocket connection to local Go daemon (:8080) failed.');
  };

  return ws;
}

// ==================== Mini-Lab Test Runner WebSocket ====================

export interface LabRunWSConfig {
  labId: string;
  files: Record<string, string>;
  race: boolean;
  testFilter?: string;
  simDropRate: number;
  simDelayMs: number;
  simPartition: string;
  onLog: (line: string) => void;
  onTrace: (ev: TraceEvent) => void;
  onTestStatus: (st: TestStatusEvent) => void;
  onComplete: (summary: {
    passed: boolean;
    exitCode: number;
    timedOut: boolean;
    raceDetected: boolean;
    durationMs: number;
    traceCount: number;
    runRecord?: TestRunRecord;
  }) => void;
  onError: (msg: string) => void;
}

export function startLabRunWebSocket(cfg: LabRunWSConfig): WebSocket {
  const ws = new WebSocket(`${DAEMON_WS_URL}/ws/run/${cfg.labId}?mode=msg`);

  ws.onopen = () => {
    ws.send(
      JSON.stringify({
        files: cfg.files,
        race: cfg.race,
        testFilter: cfg.testFilter || '',
        timeoutSec: 35,
        simDropRate: cfg.simDropRate,
        simDelayMs: cfg.simDelayMs,
        simPartition: cfg.simPartition,
      })
    );
  };

  ws.onmessage = (ev) => {
    try {
      const msg = JSON.parse(ev.data);
      switch (msg.type) {
        case 'log':
          cfg.onLog(msg.line || '');
          break;
        case 'trace':
          if (msg.event) cfg.onTrace(msg.event as TraceEvent);
          break;
        case 'test_status':
          if (msg.status) cfg.onTestStatus(msg.status as TestStatusEvent);
          break;
        case 'complete':
          cfg.onComplete({
            passed: Boolean(msg.passed),
            exitCode: Number(msg.exitCode ?? 0),
            timedOut: Boolean(msg.timedOut),
            raceDetected: Boolean(msg.raceDetected),
            durationMs: Number(msg.durationMs ?? 0),
            traceCount: Number(msg.traceCount ?? 0),
            runRecord: msg.runRecord,
          });
          break;
        case 'error':
          cfg.onError(msg.message || 'Execution error');
          break;
      }
    } catch {
      cfg.onLog(String(ev.data));
    }
  };

  ws.onerror = () => {
    cfg.onError(
      'WebSocket connection to local Go daemon (localhost:8080) failed. Make sure the daemon is running.'
    );
  };

  return ws;
}
