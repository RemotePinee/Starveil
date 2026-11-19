SELECT id, parent_id, name, sort, COALESCE(extend_filter, '') FROM category ORDER BY sort, id
