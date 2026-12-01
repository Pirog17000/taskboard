import { t } from "../lib/i18n";

export interface Project {
  id: string;
  name: string;
  prefix: string;
  description: string;
  icon: string;
  color: string;
  status: string;
  createdAt: string;
  updatedAt: string;
}

export interface Team {
  id: string;
  name: string;
  color: string;
  createdAt: string;
}

export interface Label {
  id: string;
  name: string;
  color: string;
}

export interface Subtask {
  id: string;
  ticketId: string;
  title: string;
  completed: boolean;
  position: number;
}

export interface Question {
  id: string;
  ticketId: string;
  position: number;
  text: string;
  answer: string;
  createdAt: string;
  answeredAt?: string;
}

// A link seen from one ticket. direction is set only for duplicates: "out" = this ticket duplicates key, "in" = key duplicates this ticket.
// Comment on a ticket. Author: the user's name from settings, or "Агент" for comments made through MCP.
export interface Comment {
  id: string;
  ticketId: string;
  author: string;
  body: string;
  createdAt: string;
}

export interface TicketLink {
  type: string;
  direction?: "out" | "in";
  key: string;
}

export interface Ticket {
  id: string;
  projectId: string;
  teamId?: string;
  number: number;
  title: string;
  description: string;
  status: string;
  priority: string;
  dueDate?: string;
  position: number;
  createdAt: string;
  updatedAt: string;
  // Set only while the ticket is archived
  archivedAt?: string;
  projectPrefix: string;
  labels: Label[];
  subtasks: Subtask[];
  questions?: Question[];
  comments?: Comment[];
  blockedBy: string[];
  blockedByKeys?: string[];
  openBlockers?: number;
  openBlockerKeys?: string[];
  fields?: Record<string, string>;
  links?: TicketLink[];
  // Live progress card (kind === "live"), made by scripts through upsert_live_card
  kind?: string;
  liveId?: string;
  progress?: number;
  progressText?: string;
  liveState?: "running" | "ok" | "failed";
  liveLines?: string[];
  expiresAt?: string;
}

// Данные для создания/изменения тикета. labels — имена тегов (новые создаются автоматически).
export type TicketInput = Partial<Omit<Ticket, "labels">> & { labels?: string[] };

export interface BoardColumn {
  status: string;
  tickets: Ticket[];
}

export interface Board {
  projectId: string;
  columns: BoardColumn[];
}

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(t("pages.api.error", { status: res.status, text }));
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

export interface AppInfo {
  version: string;
  repo: string;
}

// Настройки, которые хранятся на сервере (а не в браузере): имя для комментариев.
export interface AppSettings {
  userName: string;
}

export const api = {
  info: () => request<AppInfo>("/api/version"),
  projects: {
    list: () => request<Project[]>("/api/projects"),
    get: (id: string) => request<Project>(`/api/projects/${id}`),
    create: (data: Partial<Project>) =>
      request<Project>("/api/projects", {
        method: "POST",
        body: JSON.stringify(data),
      }),
    update: (id: string, data: Partial<Project>) =>
      request<Project>(`/api/projects/${id}`, {
        method: "PUT",
        body: JSON.stringify(data),
      }),
    delete: (id: string) =>
      request<void>(`/api/projects/${id}`, { method: "DELETE" }),
  },

  teams: {
    list: () => request<Team[]>("/api/teams"),
    get: (id: string) => request<Team>(`/api/teams/${id}`),
    create: (data: Partial<Team>) =>
      request<Team>("/api/teams", {
        method: "POST",
        body: JSON.stringify(data),
      }),
    update: (id: string, data: Partial<Team>) =>
      request<Team>(`/api/teams/${id}`, {
        method: "PUT",
        body: JSON.stringify(data),
      }),
    delete: (id: string) =>
      request<void>(`/api/teams/${id}`, { method: "DELETE" }),
  },

  tickets: {
    // Uploads a pasted or picked image; returns its address and the Markdown link to insert.
    uploadImage: async (id: string, file: File): Promise<{ url: string; markdown: string }> => {
      const form = new FormData();
      form.append("file", file);
      const res = await fetch(`/api/tickets/${id}/images`, { method: "POST", body: form });
      if (!res.ok) {
        let msg = await res.text();
        try {
          msg = JSON.parse(msg).error ?? msg;
        } catch {
          // not JSON: keep the raw text
        }
        throw new Error(msg);
      }
      return res.json();
    },
    // archived: "only" = archived tickets, "include" = both; no value = active tickets only
    list: (archived?: "only" | "include") =>
      request<Ticket[]>(`/api/tickets${archived ? `?archived=${archived}` : ""}`),
    get: (id: string) => request<Ticket>(`/api/tickets/${id}`),
    create: (data: TicketInput) =>
      request<Ticket>("/api/tickets", {
        method: "POST",
        body: JSON.stringify(data),
      }),
    update: (id: string, data: TicketInput) =>
      request<Ticket>(`/api/tickets/${id}`, {
        method: "PUT",
        body: JSON.stringify(data),
      }),
    delete: (id: string) =>
      request<void>(`/api/tickets/${id}`, { method: "DELETE" }),
    move: (id: string, status: string, position?: number) =>
      request<Ticket>(`/api/tickets/${id}/move`, {
        method: "POST",
        body: JSON.stringify({ status, position }),
      }),
    archive: (id: string) =>
      request<Ticket>(`/api/tickets/${id}/archive`, { method: "POST" }),
    unarchive: (id: string) =>
      request<Ticket>(`/api/tickets/${id}/unarchive`, { method: "POST" }),
    setFields: (id: string, fields: Record<string, string>) =>
      request<Ticket>(`/api/tickets/${id}/fields`, {
        method: "PUT",
        body: JSON.stringify(fields),
      }),
    addDependency: (id: string, blockedBy: string) =>
      request<Ticket>(`/api/tickets/${id}/dependencies`, {
        method: "POST",
        body: JSON.stringify({ blockedBy }),
      }),
    removeDependency: (id: string, blockedBy: string) =>
      request<Ticket>(`/api/tickets/${id}/dependencies/${encodeURIComponent(blockedBy)}`, {
        method: "DELETE",
      }),
    // type "relates_to" or "duplicates"; the ticket with this id is the source (it duplicates target).
    addLink: (id: string, target: string, type: string) =>
      request<Ticket>(`/api/tickets/${id}/links`, {
        method: "POST",
        body: JSON.stringify({ target, type }),
      }),
    removeLink: (id: string, target: string, type: string) =>
      request<Ticket>(`/api/tickets/${id}/links/${encodeURIComponent(target)}?type=${encodeURIComponent(type)}`, {
        method: "DELETE",
      }),
    addQuestion: (id: string, text: string) =>
      request<Question>(`/api/tickets/${id}/questions`, {
        method: "POST",
        body: JSON.stringify({ text }),
      }),
    addComment: (id: string, body: string) =>
      request<Comment>(`/api/tickets/${id}/comments`, {
        method: "POST",
        body: JSON.stringify({ body }),
      }),
    addSubtask: (id: string, title: string) =>
      request<Subtask>(`/api/tickets/${id}/subtasks`, {
        method: "POST",
        body: JSON.stringify({ title }),
      }),
  },

  questions: {
    answer: (id: string, answer: string) =>
      request<Question>(`/api/questions/${id}`, {
        method: "PUT",
        body: JSON.stringify({ answer }),
      }),
    delete: (id: string) =>
      request<void>(`/api/questions/${id}`, { method: "DELETE" }),
  },

  subtasks: {
    update: (id: string, title: string) =>
      request<Subtask>(`/api/subtasks/${id}`, {
        method: "PUT",
        body: JSON.stringify({ title }),
      }),
    toggle: (id: string) =>
      request<Subtask>(`/api/subtasks/${id}/toggle`, { method: "POST" }),
    delete: (id: string) =>
      request<void>(`/api/subtasks/${id}`, { method: "DELETE" }),
  },

  settings: {
    get: () => request<AppSettings>("/api/settings"),
    update: (userName: string) =>
      request<AppSettings>("/api/settings", {
        method: "PUT",
        body: JSON.stringify({ userName }),
      }),
  },

  labels: {
    list: () => request<Label[]>("/api/labels"),
    create: (data: Partial<Label>) =>
      request<Label>("/api/labels", {
        method: "POST",
        body: JSON.stringify(data),
      }),
    update: (id: string, data: Partial<Label>) =>
      request<Label>(`/api/labels/${id}`, {
        method: "PUT",
        body: JSON.stringify(data),
      }),
    delete: (id: string) =>
      request<void>(`/api/labels/${id}`, { method: "DELETE" }),
  },

  board: {
    get: (projectId?: string, archived?: "only" | "include") => {
      const params = [projectId ? `projectId=${projectId}` : "", archived ? `archived=${archived}` : ""].filter(Boolean);
      return request<Board>(`/api/board${params.length ? `?${params.join("&")}` : ""}`);
    },
  },
};

// Создаёт тикет и сразу его подзадачи по порядку; возвращает созданный тикет
export async function createTicketWithSubtasks(data: TicketInput, subtasks: string[]): Promise<Ticket> {
  const ticket = await api.tickets.create(data);
  for (const title of subtasks) {
    await api.tickets.addSubtask(ticket.id, title);
  }
  return ticket;
}
