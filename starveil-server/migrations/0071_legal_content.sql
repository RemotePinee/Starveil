-- 协议正文：Web 站内协议页读取；App 仍只读 agreement_url / privacy_url，不使用这两个键。
-- 与 URL 分开存，避免把整篇正文塞进 App 的“协议地址”字段。
INSERT IGNORE INTO `setting` (`key_name`, `value`) VALUES
('agreement_content', ''),
('privacy_content', '');
