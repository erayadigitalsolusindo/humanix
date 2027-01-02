-- +goose Up
-- Karyawan nonaktif kehilangan akses HR (employee.deactivate); yang sudah nonaktif sebelum itu disusulkan di sini. Pemilik tidak ikut.
UPDATE company_members cm SET apps = array_remove(cm.apps, 'hr') FROM employees e JOIN accounts a ON e.account_id = a.id OR (e.account_id IS NULL AND lower(a.email) = lower(e.email)), roles r
WHERE e.company_id = cm.company_id AND a.id = cm.account_id AND e.status = 'inactive' AND r.id = cm.role_id AND r.name <> 'owner'
  AND NOT EXISTS (SELECT 1 FROM employees x WHERE x.company_id = e.company_id AND x.account_id = a.id AND x.status = 'active');

-- +goose Down
UPDATE company_members cm SET apps = array_append(cm.apps, 'hr') FROM employees e JOIN accounts a ON e.account_id = a.id OR (e.account_id IS NULL AND lower(a.email) = lower(e.email))
WHERE e.company_id = cm.company_id AND a.id = cm.account_id AND e.status = 'inactive' AND NOT 'hr' = ANY(cm.apps);
