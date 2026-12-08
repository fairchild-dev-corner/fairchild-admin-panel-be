-- Gift check claims, scanned from the QR code on a member's ID.
--
-- member_qr_code is the old member portal's table (its m_id is the member
-- number, m_qr the hex-encoded code printed as the ID's QR code, qr_unix
-- when it was generated). It was loaded once from the old site's dump and
-- is only read here; IF NOT EXISTS leaves an already loaded copy alone.
-- Load it with the old site's data on each environment: this migration only
-- creates the empty table.
CREATE TABLE IF NOT EXISTS member_qr_code (
	id      INT          NOT NULL AUTO_INCREMENT,
	m_id    VARCHAR(20)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	m_qr    VARCHAR(100) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	qr_unix INT          NOT NULL,
	PRIMARY KEY (id),
	UNIQUE KEY m_id (m_id),
	UNIQUE KEY m_qr (m_qr)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci;

-- One row per member per year (Asia/Manila), so a member can't claim twice.
-- branch and category are the ledger record the member was claimed under.
-- No FK to users_panel: the claimer's name is kept as written.
CREATE TABLE gift_check_claims (
	id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
	claim_year    SMALLINT UNSIGNED NOT NULL,
	member_no     VARCHAR(20) CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	branch        VARCHAR(20)     NOT NULL DEFAULT '',
	category      VARCHAR(20)     NOT NULL DEFAULT '',
	method        ENUM('scan','manual') NOT NULL,
	claimed_by_id BIGINT UNSIGNED NOT NULL,
	claimed_by    VARCHAR(200)    NOT NULL,
	claimed_at    TIMESTAMP       NOT NULL DEFAULT CURRENT_TIMESTAMP,
	PRIMARY KEY (id),
	UNIQUE KEY uq_gift_check_claims_member_year (claim_year, member_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
