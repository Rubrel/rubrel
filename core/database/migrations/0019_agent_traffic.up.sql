-- Agent traffic (F-SEO-03, ADR 0085): the administrator's rule for each agent, the site's defaults, and
-- counts of the visits of bots. A visit is never stored: no address, no User-Agent, no path, only a number
-- of requests per hour, agent, class and outcome, forgotten after the retention.

CREATE TABLE agent_rules (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL CHECK (name <> ''),
    -- The https origin of the agent's key directory; only a verified request is matched by it.
    origin     text,
    -- The product token of its User-Agent ("GPTBot"); a restriction applies to whoever claims it.
    token      text,
    policy     text NOT NULL CHECK (policy IN ('allow', 'limit', 'block')),
    -- Requests a minute, for a limit.
    rate       integer NOT NULL DEFAULT 0 CHECK (rate >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (origin IS NOT NULL OR token IS NOT NULL),
    CHECK (policy <> 'limit' OR rate > 0)
);
CREATE UNIQUE INDEX agent_rules_origin_idx ON agent_rules (origin) WHERE origin IS NOT NULL;
CREATE UNIQUE INDEX agent_rules_token_idx ON agent_rules (lower(token)) WHERE token IS NOT NULL;

-- One row: the defaults for a verified agent no rule names, and how long the counts are kept.
CREATE TABLE agent_settings (
    id             boolean PRIMARY KEY DEFAULT true CHECK (id),
    default_policy text NOT NULL DEFAULT 'allow' CHECK (default_policy IN ('allow', 'limit', 'block')),
    default_rate   integer NOT NULL DEFAULT 60 CHECK (default_rate > 0),
    retention_days integer NOT NULL DEFAULT 30 CHECK (retention_days BETWEEN 1 AND 365)
);
INSERT INTO agent_settings (id) VALUES (true);

CREATE TABLE agent_traffic (
    bucket   timestamptz NOT NULL,
    agent    text NOT NULL,
    class    text NOT NULL CHECK (class IN ('verified', 'claimed', 'human')),
    decision text NOT NULL CHECK (decision IN ('served', 'throttled', 'blocked')),
    reason   text NOT NULL,
    requests bigint NOT NULL CHECK (requests > 0),
    PRIMARY KEY (bucket, agent, class, decision, reason)
);
