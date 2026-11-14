SELECT b.id, b.title, b.subtitle, b.layout, b.slot
FROM home_block b
WHERE b.status = 'published'
