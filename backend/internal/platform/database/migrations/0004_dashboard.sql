ALTER TABLE organizations ADD COLUMN two_step_required boolean NOT NULL DEFAULT false;

ALTER TABLE sessions
    ADD COLUMN browser text,
    ADD CONSTRAINT sessions_browser_length CHECK (char_length(browser) BETWEEN 1 AND 255);
