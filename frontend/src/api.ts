import type { Poll, User } from "./types";

// In production VITE_API_URL is the deployed backend origin, e.g.
// https://pulsepoll-api.onrender.com. Locally it is empty and Vite's dev
// proxy forwards /api to the Go server on :8080.
const API_BASE = (import.meta.env.VITE_API_URL as string | undefined)?.replace(/\/$/, "") ?? "";

const TOKEN_KEY = "pulsepoll:token";
const USER_KEY = "pulsepoll:user";
const VOTER_KEY = "pulsepoll:voterId";

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY);
}

export function getSavedUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_KEY);
    return raw ? (JSON.parse(raw) as User) : null;
  } catch {
    return null;
  }
}

export function saveSession(token: string, user: User) {
  localStorage.setItem(TOKEN_KEY, token);
  localStorage.setItem(USER_KEY, JSON.stringify(user));
}

export function clearSession() {
  localStorage.removeItem(TOKEN_KEY);
  localStorage.removeItem(USER_KEY);
}

/**
 * A stable anonymous id for this browser, used by the backend to enforce
 * one vote per person per poll without forcing voters to sign up.
 */
export function getVoterId(): string {
  let id = localStorage.getItem(VOTER_KEY);
  if (!id) {
    id = crypto.randomUUID();
    localStorage.setItem(VOTER_KEY, id);
  }
  return id;
}

export function votedOption(slug: string): string | null {
  return localStorage.getItem(`pulsepoll:voted:${slug}`);
}

export function rememberVote(slug: string, optionId: string) {
  localStorage.setItem(`pulsepoll:voted:${slug}`, optionId);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Content-Type", "application/json");
  const token = getToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);

  let res: Response;
  try {
    res = await fetch(`${API_BASE}${path}`, { ...init, headers });
  } catch {
    throw new ApiError(0, "Could not reach the server. Check your connection and try again.");
  }
  const data = (await res.json().catch(() => ({}))) as { error?: string };
  if (!res.ok) {
    throw new ApiError(res.status, data.error ?? `Request failed (${res.status})`);
  }
  return data as T;
}

interface SessionResponse {
  token: string;
  user: User;
}

export const api = {
  signup: (name: string, email: string, password: string) =>
    request<SessionResponse>("/api/auth/signup", {
      method: "POST",
      body: JSON.stringify({ name, email, password }),
    }),

  login: (email: string, password: string) =>
    request<SessionResponse>("/api/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),

  createPoll: (question: string, description: string, options: string[]) =>
    request<{ poll: Poll }>("/api/polls", {
      method: "POST",
      body: JSON.stringify({ question, description, options }),
    }),

  myPolls: () => request<{ polls: Poll[] }>("/api/polls/mine"),

  getPoll: (slug: string) => request<{ poll: Poll }>(`/api/polls/${slug}`),

  vote: (slug: string, optionId: string) =>
    request<{ poll: Poll }>(`/api/polls/${slug}/vote`, {
      method: "POST",
      body: JSON.stringify({ optionId, voterId: getVoterId() }),
    }),

  closePoll: (slug: string) =>
    request<{ poll: Poll }>(`/api/polls/${slug}/close`, { method: "POST" }),

  reopenPoll: (slug: string) =>
    request<{ poll: Poll }>(`/api/polls/${slug}/reopen`, { method: "POST" }),

  deletePoll: (slug: string) =>
    request<{ deleted: boolean }>(`/api/polls/${slug}`, { method: "DELETE" }),

  /** URL of the Server-Sent Events stream that pushes live results. */
  streamUrl: (slug: string) => `${API_BASE}/api/polls/${slug}/stream`,
};

export function shareUrl(slug: string): string {
  return `${window.location.origin}/p/${slug}`;
}
