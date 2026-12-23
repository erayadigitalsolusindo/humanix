-- Hanya membaca. Daftar akun HR dan kesiapannya masuk IAS; dipakai eraya_accounting/scripts/akun-belum-di-hr.sql.
-- Cara pakai: docs/PERALIHAN-LOGIN-IAS.md langkah 2.
SET default_transaction_read_only = on;
SELECT lower(a.email) || '|' || CASE
    WHEN a.status <> 'active' THEN 'akun HR nonaktif'
    WHEN NOT EXISTS (SELECT 1 FROM company_members m WHERE m.account_id = a.id AND 'ias' = ANY(m.apps)) THEN 'ada di HR, belum diberi akses IAS'
    WHEN a.email_verified_at IS NULL AND a.email NOT LIKE '%@tanpa-email.invalid' THEN 'email di HR belum terverifikasi'
    ELSE 'siap' END
FROM accounts a ORDER BY 1;
