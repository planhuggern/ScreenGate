-- +goose Up
CREATE TABLE daily_bonuses_new (
    user TEXT NOT NULL,
    date TEXT NOT NULL,
    seconds INTEGER NOT NULL CHECK (seconds BETWEEN -86400 AND 86400),
    PRIMARY KEY (user, date)
);
INSERT INTO daily_bonuses_new SELECT user, date, seconds FROM daily_bonuses;
DROP TABLE daily_bonuses;
ALTER TABLE daily_bonuses_new RENAME TO daily_bonuses;

-- +goose Down
CREATE TABLE daily_bonuses_new (
    user TEXT NOT NULL,
    date TEXT NOT NULL,
    seconds INTEGER NOT NULL CHECK (seconds BETWEEN 0 AND 86400),
    PRIMARY KEY (user, date)
);
INSERT INTO daily_bonuses_new SELECT user, date, seconds FROM daily_bonuses WHERE seconds >= 0;
DROP TABLE daily_bonuses;
ALTER TABLE daily_bonuses_new RENAME TO daily_bonuses;
