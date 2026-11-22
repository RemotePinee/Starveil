SELECT b.id, b.title, b.subtitle, b.layout, b.slot, b.category_id
FROM home_block b
WHERE b.status = 'published'
