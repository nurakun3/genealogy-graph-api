BEGIN;
INSERT INTO people (name) VALUES
    ('Канат (дедушка)'),
    ('Айгуль (бабушка)'),
    ('Арман (отец)'),
    ('Динара (тётя)'),
    ('Алия (мать)'),
    ('Санжар (внук)');

INSERT INTO relationships (parent_id, child_id) VALUES
    (1, 3),
    (2, 3),
    (1, 4),
    (2, 4),
    (3, 6),
    (5, 6);
COMMIT;
