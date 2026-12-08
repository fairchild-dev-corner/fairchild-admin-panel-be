-- Who may claim a gift check, uploaded from Membership > GC List (the
-- distribution masterlist as an Excel file). Replaced as a whole on every
-- upload, which is logged in gift_check_list_uploads. While it has rows,
-- only the members on it can claim; while it is empty the Gift Checks page
-- falls back to "regular or associate with an open ledger account".
--
-- member_key is the badge number compared ignoring case and leading zeros
-- (see listKey in the gift checks service), so "2712" in the file matches
-- the member "002712". member_no is the badge number as shown (all-digit ones
-- padded to six digits, like the ledgers).
CREATE TABLE IF NOT EXISTS gift_check_list (
	id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	member_key       VARCHAR(50)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	member_no        VARCHAR(50)  CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci NOT NULL,
	listed_name      VARCHAR(255) NOT NULL DEFAULT '',
	geographic_group VARCHAR(255) NOT NULL DEFAULT '',
	created_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE KEY uq_gift_check_list_key (member_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS gift_check_list_uploads (
	id                        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	file_name                 VARCHAR(255) NULL,
	member_count              INT NOT NULL,
	uploaded_by_user_panel_id BIGINT UNSIGNED NOT NULL,
	uploaded_by_name          VARCHAR(255) NOT NULL,
	uploaded_at               TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
