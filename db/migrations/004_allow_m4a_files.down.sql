-- Fails if any m4a files exist, rather than deleting them.
ALTER TABLE files DROP CONSTRAINT files_format_check;
ALTER TABLE files ADD CONSTRAINT files_format_check CHECK (format IN ('mp3', 'aac', 'wav', 'aiff'));
