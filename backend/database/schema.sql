CREATE DATABASE IF NOT EXISTS gitnova_go_dev
    CHARACTER SET utf8mb4
    COLLATE utf8mb4_0900_ai_ci;

USE gitnova_go_dev;

CREATE TABLE IF NOT EXISTS users (
    id BIGINT NOT NULL AUTO_INCREMENT,

    username VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_cs NOT NULL,
    email VARCHAR(254) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,

    display_name VARCHAR(100) NOT NULL DEFAULT '',
    avatar_url VARCHAR(512) NULL,
    bio TEXT NULL,

    email_verified_at DATETIME(6) NULL,
    disabled_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (id),
    UNIQUE KEY uk_users_username (username),
    UNIQUE KEY uk_users_email (email)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS repositories (
    id CHAR(36)
    CHARACTER SET ascii
    COLLATE ascii_bin
    NOT NULL,

    owner_id BIGINT NOT NULL,

    name VARCHAR(100)
        CHARACTER SET utf8mb4
        COLLATE utf8mb4_0900_as_cs NOT NULL,

    description VARCHAR(500) NOT NULL DEFAULT '',

    visibility ENUM('public', 'private')
        NOT NULL DEFAULT 'public',

    default_branch VARCHAR(128)
        NOT NULL DEFAULT 'main',

    created_at DATETIME(6)
        NOT NULL DEFAULT CURRENT_TIMESTAMP(6),

    PRIMARY KEY (id),

    UNIQUE KEY uk_repositories_owner_name (
        owner_id,
        name
    ),

    CONSTRAINT fk_repositories_owner
        FOREIGN KEY (owner_id)
        REFERENCES users(id)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS personal_access_tokens (
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    user_id BIGINT NOT NULL,
    name VARCHAR(100) NOT NULL,
    token_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    scope ENUM('read', 'write') NOT NULL,
    created_at DATETIME(6) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    revoked_at DATETIME(6) NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uk_pat_token_hash (token_hash),
    KEY ix_pat_user (user_id),
    CONSTRAINT fk_pat_user FOREIGN KEY (user_id) REFERENCES users(id)
) ENGINE=InnoDB;

