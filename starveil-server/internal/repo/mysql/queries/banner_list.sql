SELECT b.id, b.title, b.subtitle, b.pic, b.vod_id, b.url, b.style
FROM banner b
WHERE b.status = 'published'
