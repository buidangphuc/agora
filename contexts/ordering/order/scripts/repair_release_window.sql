UPDATE orders SET delivered_at = COALESCE(shipped_at, completed_at, updated_at),
    auto_complete_at = CASE WHEN status = 3 AND auto_complete_at IS NULL THEN now() + interval '7 days' ELSE auto_complete_at END
WHERE status IN (3, 4) AND delivered_at IS NULL AND tracking_number !~ '^CC[0-9]{10}$';
