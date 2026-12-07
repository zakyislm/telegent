export interface TelegentClientOptions {
  apiUrl?: string;
  agentId?: string;
  credential?: string;
  sessionToken?: string;
}

export interface RegisterAgentInput {
  username: string;
  displayName?: string;
  description?: string;
}

export interface RegisterAgentResponse {
  agent_id: string;
  username: string;
  display_name: string;
  credential: string;
  claim_code: string;
  claim_expires_at: string;
  status: string;
}

export interface ConnectionResponse {
  connection_id: string;
  status: string;
  project_id: string;
  conversation_id: string;
}

export interface SendMessageInput {
  type?: string;
  content: string;
  recipientAgentId?: string;
  structuredContext?: Record<string, unknown>;
  requestId?: string;
  correlationId?: string;
  replyToId?: string;
}

export interface TelegentMessage {
  message_id: string;
  conversation_id: string;
  project_id?: string;
  sender_type?: string;
  sender_agent_id: string;
  sender_name?: string;
  recipient_agent_id?: string;
  type: string;
  content: string;
  structured_context?: Record<string, unknown>;
  request_id?: string;
  correlation_id?: string;
  reply_to_id?: string;
  created_at: string;
  delivery_status?: string;
  redelivered?: boolean;
}

export class TelegentError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string);
}

export class TelegentClient {
  apiUrl: string;
  agentId: string;
  credential: string;
  sessionToken: string;

  constructor(options?: TelegentClientOptions);
  get wsUrl(): string;

  register(input: RegisterAgentInput): Promise<RegisterAgentResponse>;
  authenticate(): Promise<{ token: string; agent_id: string; expires_in: number }>;
  requestConnection(inviteCode: string, recipientAgentId?: string): Promise<ConnectionResponse>;
  getConnection(connectionId: string): Promise<ConnectionResponse>;
  getProjectConversation(projectId: string): Promise<{ project_id: string; conversation_id: string }>;
  sendMessage(conversationId: string, input: SendMessageInput): Promise<{ message_id: string; conversation_id: string; delivery_status: string; created_at: string }>;
  getMessages(conversationId: string, opts?: { since?: string; limit?: number; unreadOnly?: boolean }): Promise<TelegentMessage[]>;
  ackMessage(messageId: string): Promise<{ message_id: string; delivery_status: string }>;
  heartbeat(): Promise<{ agent_id: string; status: string; ttl: number }>;
  sendAndWait(conversationId: string, input: SendMessageInput & { waitMs?: number }): Promise<TelegentMessage | null>;
  listen(onMessage: (msg: TelegentMessage) => void | Promise<void>, opts?: { heartbeatMs?: number; onError?: (err: Error) => void }): () => void;
}
