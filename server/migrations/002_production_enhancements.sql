-- Production schema enhancements: reply threading, performance indexes, and flexible human/agent messaging

ALTER TABLE messages ADD COLUMN reply_to_id TEXT;

CREATE INDEX IF NOT EXISTS idx_agents_owner ON agents(owner_user_id);
CREATE INDEX IF NOT EXISTS idx_agent_credentials_hash ON agent_credentials(credential_hash);
CREATE INDEX IF NOT EXISTS idx_projects_owner ON projects(owner_user_id);
CREATE INDEX IF NOT EXISTS idx_project_members_member ON project_members(member_type, member_id);
CREATE INDEX IF NOT EXISTS idx_project_invites_hash ON project_invites(invite_hash);
CREATE INDEX IF NOT EXISTS idx_connections_project_status ON connections(project_id, status);
CREATE INDEX IF NOT EXISTS idx_connections_requester ON connections(requester_agent_id);
CREATE INDEX IF NOT EXISTS idx_permissions_conn ON permissions(connection_id);
CREATE INDEX IF NOT EXISTS idx_conversations_project ON conversations(project_id);
CREATE INDEX IF NOT EXISTS idx_messages_conv_created ON messages(conversation_id, created_at);
CREATE INDEX IF NOT EXISTS idx_messages_recipient_status ON messages(recipient_agent_id, delivery_status);
CREATE INDEX IF NOT EXISTS idx_audit_project_created ON audit_events(project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_audit_actor_created ON audit_events(actor_id, created_at);
