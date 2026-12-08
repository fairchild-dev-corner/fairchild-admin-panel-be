-- Who receives election tokens, and how much (pesos), kept apart from the
-- voters' master list so uploading one never changes the other. A member can
-- be a token recipient without being a voter and the other way round.
-- Replaced as a whole on every token list upload, which is logged in
-- voter_token_list_uploads. fairchild_be reads it for the member portal's
-- "Claim Your Token" button.
CREATE TABLE IF NOT EXISTS voter_token_list (
	id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	user_id          BIGINT UNSIGNED NOT NULL,
	member_no        VARCHAR(50)  NOT NULL,
	listed_name      VARCHAR(255) NOT NULL DEFAULT '',
	attendance_token DECIMAL(10,2) NOT NULL DEFAULT 0,
	survey_token     DECIMAL(10,2) NOT NULL DEFAULT 0,
	lucky_pick_token DECIMAL(10,2) NOT NULL DEFAULT 0,
	created_at       TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE KEY uq_voter_token_list_user (user_id),
	KEY idx_voter_token_list_member (member_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS voter_token_list_uploads (
	id                        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
	file_name                 VARCHAR(255) NULL,
	member_count              INT NOT NULL,
	uploaded_by_user_panel_id BIGINT UNSIGNED NOT NULL,
	uploaded_by_name          VARCHAR(255) NOT NULL,
	uploaded_at               TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- Carry over the tokens already uploaded with the master list. The old
-- columns on voter_master_list are no longer read or written.
INSERT IGNORE INTO voter_token_list (user_id, member_no, listed_name, attendance_token, survey_token, lucky_pick_token)
SELECT user_id, member_no, listed_name, attendance_token, survey_token, lucky_pick_token
FROM voter_master_list
WHERE attendance_token + survey_token + lucky_pick_token > 0;
