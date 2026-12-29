-- 二级代理：代理域名上显示代理自己的站名、Logo 和公告。只影响页面显示，和计费无关。

CREATE TABLE IF NOT EXISTS agent_brands (
    agent_id             BIGINT PRIMARY KEY REFERENCES agents(user_id),
    site_name            VARCHAR(50) NOT NULL DEFAULT '',
    site_logo            TEXT NOT NULL DEFAULT '',
    announcement_title   VARCHAR(100) NOT NULL DEFAULT '',
    announcement_content TEXT NOT NULL DEFAULT '',
    announcement_version INT NOT NULL DEFAULT 0,
    announcement_at      TIMESTAMPTZ NULL,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE agent_brands IS '代理站的品牌和当前公告';
COMMENT ON COLUMN agent_brands.site_name IS '为空表示整站跟随主站的品牌和公告';
COMMENT ON COLUMN agent_brands.site_logo IS 'data:image/...;base64 格式，不接受外部链接';
COMMENT ON COLUMN agent_brands.announcement_version IS '公告每改一次加 1，读过旧公告的客户会重新看到';

-- 不建到 users 的外键，和其他代理表一致：客户删除后记录留着也没有影响。
CREATE TABLE IF NOT EXISTS agent_announcement_reads (
    agent_id BIGINT NOT NULL REFERENCES agents(user_id),
    user_id  BIGINT NOT NULL,
    version  INT NOT NULL,
    read_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (agent_id, user_id)
);

COMMENT ON TABLE agent_announcement_reads IS '用户最后读过的代理公告版本';
