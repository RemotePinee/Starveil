SELECT id FROM category WHERE COALESCE(parent_id, 0) = 0 ORDER BY sort, id
