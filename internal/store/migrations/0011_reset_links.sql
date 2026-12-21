-- An invitation with a user is a new-password link for that host. It works
-- once, like an invitation, and only the admin can make one.
ALTER TABLE invites ADD COLUMN user_id INTEGER REFERENCES users (id) ON DELETE CASCADE;
