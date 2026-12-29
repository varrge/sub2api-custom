-- 二级代理：品牌改动要主站审核通过才生效；代理站可以有自己的联系方式和文档链接。

ALTER TABLE agent_brands ADD COLUMN IF NOT EXISTS contact_info VARCHAR(200) NOT NULL DEFAULT '';
ALTER TABLE agent_brands ADD COLUMN IF NOT EXISTS doc_url VARCHAR(500) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS agent_brand_submissions (
    id                   BIGSERIAL PRIMARY KEY,
    agent_id             BIGINT NOT NULL UNIQUE REFERENCES agents(user_id),
    site_name            VARCHAR(50) NOT NULL,
    site_logo            TEXT NOT NULL,
    contact_info         VARCHAR(200) NOT NULL,
    doc_url              VARCHAR(500) NOT NULL,
    announcement_title   VARCHAR(100) NOT NULL,
    announcement_content TEXT NOT NULL,
    status               VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'rejected')),
    reject_reason        VARCHAR(500) NOT NULL DEFAULT '',
    submitted_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE agent_brand_submissions IS '代理提交、还没有生效的品牌，每个代理最多一份；审核通过后移到 agent_brands';
COMMENT ON COLUMN agent_brand_submissions.id IS '每次提交都换新编号，避免管理员批准了没看过的内容';
