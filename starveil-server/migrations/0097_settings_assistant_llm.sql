-- 0097_settings_assistant_llm.sql
--
-- 助手模型改为后台可配：base_url / model / api_key（AES-256-GCM 密文）/ 埋点来源。
-- 只加设置种子，不改已有结构。api_key 的加解密主密钥只在 ASSISTANT_SECRET_KEY。

INSERT INTO `setting` (`key_name`, `value`) VALUES
 ('assistant.llm.base_url', ''),
 ('assistant.llm.model', ''),
 ('assistant.llm.api_key', ''),
 ('assistant.event.origins', '')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;

-- 回滚：DELETE FROM setting WHERE key_name IN
--   ('assistant.llm.base_url','assistant.llm.model','assistant.llm.api_key','assistant.event.origins');
