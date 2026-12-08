-- Single-row switch for the gift check period, set from Membership > Gift
-- Check Controller (admin password required). While it's off, members don't
-- see "Claim your Gift Check" on the member site's dashboard. fairchild_be
-- reads this row (it never writes it), like election_control.
CREATE TABLE gift_check_control (
	id                       TINYINT UNSIGNED NOT NULL DEFAULT 1,
	enabled                  BOOLEAN          NOT NULL DEFAULT FALSE,
	updated_by_user_panel_id BIGINT UNSIGNED  DEFAULT NULL,
	updated_by_name          VARCHAR(200)     DEFAULT NULL,
	updated_at               TIMESTAMP        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
	PRIMARY KEY (id),
	CONSTRAINT chk_gift_check_control_singleton CHECK (id = 1),
	CONSTRAINT fk_gift_check_control_user FOREIGN KEY (updated_by_user_panel_id) REFERENCES users_panel(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO gift_check_control (id, enabled) VALUES (1, FALSE);
