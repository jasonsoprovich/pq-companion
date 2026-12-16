-- Hand translations for the Dec 16 patch (quests @ b4b932f). Same block
-- markers as manual-2026-11-22.sql. Upstream assigns the new loottable and
-- lootdrop ids by name with MySQL @session variables, so these files are
-- MANUAL_ONLY: the ids here come from the same name lookups, done with
-- subqueries. The live server's ids differ from ours; nothing in PQC keys on
-- them.

-- @@ after: 2026_12_03_Planar_Encounter_Loot.sql
-- MANUAL_ONLY. Xegony event minis and Rathe Councilmen get a 25% gear roll,
-- Avatar of the Elements an always-on essence, the Air bow staff 12%, and
-- Rallos Zek the Warlord's Blade of War weight goes 16.666 -> 35.
INSERT INTO lootdrop (name)
SELECT column1 FROM (VALUES ('PQ Xegony Event Mini Loot'),
  ('PQ Rathe Council Earth Loot'), ('PQ Avatar of the Elements Essences'),
  ('PQ Plane of Air Featherwood Bow Staff'))
WHERE column1 NOT IN (SELECT name FROM lootdrop);

INSERT INTO lootdrop_entries (lootdrop_id, item_id, item_charges, equip_item, chance)
SELECT (SELECT MIN(id) FROM lootdrop WHERE name = v.column1), v.column2, 1, 0, 100
FROM (VALUES
  ('PQ Xegony Event Mini Loot', 2630), ('PQ Xegony Event Mini Loot', 9959),
  ('PQ Xegony Event Mini Loot', 22889), ('PQ Xegony Event Mini Loot', 10231),
  ('PQ Xegony Event Mini Loot', 15871), ('PQ Xegony Event Mini Loot', 9480),
  ('PQ Xegony Event Mini Loot', 15841), ('PQ Xegony Event Mini Loot', 20896),
  ('PQ Xegony Event Mini Loot', 27986), ('PQ Xegony Event Mini Loot', 24587),
  ('PQ Xegony Event Mini Loot', 27273), ('PQ Xegony Event Mini Loot', 24569),
  ('PQ Rathe Council Earth Loot', 16154), ('PQ Rathe Council Earth Loot', 19144),
  ('PQ Rathe Council Earth Loot', 20453), ('PQ Rathe Council Earth Loot', 20454),
  ('PQ Rathe Council Earth Loot', 25983), ('PQ Rathe Council Earth Loot', 8780),
  ('PQ Rathe Council Earth Loot', 16637), ('PQ Rathe Council Earth Loot', 27106),
  ('PQ Rathe Council Earth Loot', 3223), ('PQ Rathe Council Earth Loot', 15840),
  ('PQ Rathe Council Earth Loot', 27290), ('PQ Rathe Council Earth Loot', 11096),
  ('PQ Rathe Council Earth Loot', 11103), ('PQ Rathe Council Earth Loot', 11054),
  ('PQ Avatar of the Elements Essences', 16263),
  ('PQ Avatar of the Elements Essences', 16262),
  ('PQ Avatar of the Elements Essences', 32111),
  ('PQ Avatar of the Elements Essences', 16265),
  ('PQ Plane of Air Featherwood Bow Staff', 30194)) v
WHERE true
ON CONFLICT (lootdrop_id, item_id) DO UPDATE SET chance = excluded.chance;

-- The six named Xegony minis share 97054 with the ordinary adds: clone it.
INSERT INTO loottable (name, mincash, maxcash, avgcoin, done, min_expansion,
  max_expansion, content_flags, content_flags_disabled)
SELECT 'PQ Xegony Event Named Minis', mincash, maxcash, avgcoin, done,
  min_expansion, max_expansion, content_flags, content_flags_disabled
FROM loottable WHERE id = 97054
  AND NOT EXISTS (SELECT 1 FROM loottable WHERE name = 'PQ Xegony Event Named Minis');

INSERT OR IGNORE INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT (SELECT MIN(id) FROM loottable WHERE name = 'PQ Xegony Event Named Minis'),
  lootdrop_id, multiplier, probability, droplimit, mindrop, multiplier_min
FROM loottable_entries
WHERE loottable_id = 97054
  AND lootdrop_id NOT IN (SELECT id FROM lootdrop WHERE name IN
    ('PQ Xegony Event Mini Loot', 'PQ Plane of Air Featherwood Bow Staff'));

UPDATE npc_types
SET loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Xegony Event Named Minis')
WHERE id IN (215005, 215403, 215404, 215405, 215407, 215408) AND loottable_id = 97054;

INSERT INTO loottable (id, name)
SELECT 102015, 'Muzlakh the Chosen'
WHERE EXISTS (SELECT 1 FROM npc_types WHERE id = 215053 AND loottable_id = 102015)
  AND NOT EXISTS (SELECT 1 FROM loottable WHERE id = 102015);

INSERT INTO loottable (name)
SELECT 'PQ Rathe Councilmen'
WHERE NOT EXISTS (SELECT 1 FROM loottable WHERE name = 'PQ Rathe Councilmen');

UPDATE npc_types
SET loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Rathe Councilmen')
WHERE id IN (222003, 222039) AND loottable_id = 0;

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT DISTINCT n.loottable_id,
  (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Xegony Event Mini Loot'), 1, 25, 1, 1, 0
FROM npc_types n
WHERE (n.id IN (215005, 215403, 215404, 215405, 215407, 215408)
       AND n.loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Xegony Event Named Minis'))
   OR (n.id = 215053 AND n.loottable_id = 102015)
UNION ALL
SELECT DISTINCT n.loottable_id,
  (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Rathe Council Earth Loot'), 1, 25, 1, 1, 0
FROM npc_types n
WHERE n.id IN (222003, 222039)
  AND n.loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Rathe Councilmen')
UNION ALL
SELECT n.loottable_id,
  (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Avatar of the Elements Essences'), 1, 100, 1, 1, 0
FROM npc_types n WHERE n.id = 223134 AND n.loottable_id = 97078
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET probability = excluded.probability;

UPDATE lootdrop_entries SET chance = 12
WHERE lootdrop_id = 115541 AND item_id = 30194 AND chance = 10;

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT lt.id, (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Plane of Air Featherwood Bow Staff'),
  1, 12, 1, 1, 0
FROM loottable lt
WHERE lt.id IN (3219, 3244, 4250, 6115, 6116, 6119, 6164, 6266, 6513, 6635,
  6918, 7026, 7028, 7055, 87580, 87582, 89958, 97051, 97052, 97054, 97055,
  97057, 102015)
   OR lt.id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Xegony Event Named Minis')
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET probability = excluded.probability;

UPDATE lootdrop_entries SET chance = 35
WHERE lootdrop_id = 22974 AND item_id = 25989 AND chance BETWEEN 16.66 AND 16.67
  AND EXISTS (SELECT 1 FROM npc_types n JOIN loottable_entries l
              ON l.loottable_id = n.loottable_id
              WHERE n.id = 214312 AND l.loottable_id = 14412 AND l.lootdrop_id = 22974);

-- Upstream's closing check: 10 NPCs carry one of the new rolls.
SELECT (SELECT COUNT(DISTINCT n.id) FROM npc_types n
        JOIN loottable_entries l ON l.loottable_id = n.loottable_id
        JOIN lootdrop d ON d.id = l.lootdrop_id
        WHERE n.id IN (215005, 215053, 215403, 215404, 215405, 215407, 215408,
                       222003, 222039, 223134)
          AND d.name IN ('PQ Xegony Event Mini Loot', 'PQ Rathe Council Earth Loot',
                         'PQ Avatar of the Elements Essences')) = 10;
SELECT (SELECT chance FROM lootdrop_entries WHERE lootdrop_id = 22974 AND item_id = 25989) = 35;
SELECT (SELECT chance FROM lootdrop_entries WHERE lootdrop_id = 115541 AND item_id = 30194) = 12;

-- @@ after: 2026_12_03_PoAir_Xegony_Rainbow.sql
-- MANUAL_ONLY. The portal door; our doors.id has no auto-increment default.
INSERT INTO doors (id, doorid, zone, name, pos_x, pos_y, pos_z, heading,
  opentype, lockpick, dest_zone)
SELECT (SELECT MAX(id) + 1 FROM doors), 3, 'poair', 'POARNBOW502', -17, 0, 2,
  130, 58, -1, 'NONE'
WHERE NOT EXISTS (SELECT 1 FROM doors WHERE zone = 'poair' AND doorid = 3);

-- @@ after: 2026_12_03_Time_Phase_3_Loot.sql
-- MANUAL_ONLY. Splits the Deathbringers and warboars off their shared
-- Phase 3 tables and gives each a 10.5% Blade of War bonus roll.
INSERT INTO loottable (name, mincash, maxcash, avgcoin, done, min_expansion,
  max_expansion, content_flags, content_flags_disabled)
SELECT p.column2, b.mincash, b.maxcash, b.avgcoin, b.done, b.min_expansion,
  b.max_expansion, b.content_flags, b.content_flags_disabled
FROM loottable b
JOIN (VALUES (14304, 'PQ Time Phase 3 Named'), (14306, 'PQ Time Phase 3 Skullsmash')) p
  ON p.column1 = b.id
WHERE p.column2 NOT IN (SELECT name FROM loottable);

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT CASE loottable_id
         WHEN 14304 THEN (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Named')
         ELSE (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Skullsmash') END,
  lootdrop_id, multiplier, probability, droplimit, mindrop, multiplier_min
FROM loottable_entries WHERE loottable_id IN (14304, 14306)
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET probability = excluded.probability;

UPDATE npc_types
SET loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Named')
WHERE id IN (223083, 223084, 223096, 223108, 223109) AND loottable_id = 14304;

UPDATE npc_types
SET loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Skullsmash')
WHERE id = 223097 AND loottable_id = 14306;

INSERT INTO lootdrop (name)
SELECT column1 FROM (VALUES ('PQ Time Phase 3 Bonus'), ('PQ Time Phase 3 Bonus - Skullsmash'))
WHERE column1 NOT IN (SELECT name FROM lootdrop);

INSERT INTO lootdrop_entries (lootdrop_id, item_id, item_charges, equip_item, chance)
SELECT id, 25989, 1, 0, 10.5 FROM lootdrop
WHERE name IN ('PQ Time Phase 3 Bonus', 'PQ Time Phase 3 Bonus - Skullsmash')
ON CONFLICT (lootdrop_id, item_id) DO UPDATE SET chance = excluded.chance;

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT DISTINCT n.loottable_id,
  CASE WHEN n.id = 223097
    THEN (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Time Phase 3 Bonus - Skullsmash')
    ELSE (SELECT MIN(id) FROM lootdrop WHERE name = 'PQ Time Phase 3 Bonus') END,
  1, 100, 0, 0, 0
FROM npc_types n
WHERE (n.id IN (223083, 223084, 223096, 223108, 223109)
       AND n.loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Named'))
   OR (n.id = 223097
       AND n.loottable_id = (SELECT MIN(id) FROM loottable WHERE name = 'PQ Time Phase 3 Skullsmash'))
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET probability = excluded.probability;

-- @@ after: 2026_12_04_Time_Early_Phase_Catchup_Loot.sql
-- MANUAL_ONLY. Each of 26 P1-P3 bosses moves to its own clone of its table
-- (existing loot kept) plus a class catch-up roll (8/12/15% by phase), a 25%
-- themed-gear roll and, on some, a 25% Elemental armor mold/pattern roll.
CREATE TEMP TABLE jan_pool (pool_id INTEGER PRIMARY KEY, drop_name TEXT NOT NULL);
INSERT INTO jan_pool VALUES
  (1, 'PQ Jan Time Catch-up - Priest'), (2, 'PQ Jan Time Catch-up - Caster'),
  (3, 'PQ Jan Time Catch-up - Tank'), (4, 'PQ Jan Time Catch-up - Pure Melee'),
  (5, 'PQ Jan Time Catch-up - Hybrid');

CREATE TEMP TABLE jan_item (item_id INTEGER PRIMARY KEY, pool_id INTEGER NOT NULL);
INSERT INTO jan_item (pool_id, item_id) VALUES
  (1, 26867), (1, 24576), (1, 21893),
  (2, 26897), (2, 26748), (2, 27407), (2, 29198),
  (3, 13680), (3, 6512), (3, 13690),
  (4, 27991), (4, 24647), (4, 25220),
  (5, 26739), (5, 27989), (5, 24696);

CREATE TEMP TABLE jan_boss (npc_id INTEGER PRIMARY KEY, probability INTEGER NOT NULL,
  pool_id INTEGER NOT NULL, original_table_id INTEGER, bonus_table_id INTEGER);
INSERT INTO jan_boss (npc_id, probability, pool_id) VALUES
  (223018, 8, 2), (223029, 8, 4), (223032, 8, 3), (223037, 8, 1), (223044, 8, 5),
  (223072, 12, 4), (223073, 12, 5), (223074, 12, 3), (223075, 12, 2), (223076, 12, 1),
  (223083, 15, 3), (223084, 15, 4), (223090, 15, 2), (223091, 15, 1), (223096, 15, 5),
  (223097, 15, 3), (223101, 15, 2), (223105, 15, 4), (223108, 15, 5), (223109, 15, 3),
  (223115, 15, 2), (223116, 15, 1), (223123, 15, 1), (223124, 15, 4), (223131, 15, 2),
  (223132, 15, 5);

SELECT (SELECT COUNT(*) FROM jan_boss b JOIN npc_types n ON n.id = b.npc_id
        JOIN loottable t ON t.id = n.loottable_id) = 26;
SELECT (SELECT COUNT(*) FROM jan_item j JOIN items i ON i.id = j.item_id) = 16;
-- The Phase 3 patch ran first (its six bonus rolls get copied below).
SELECT (SELECT COUNT(DISTINCT n.id) FROM npc_types n
        JOIN loottable_entries e ON e.loottable_id = n.loottable_id
        JOIN lootdrop d ON d.id = e.lootdrop_id
        JOIN lootdrop_entries i ON i.lootdrop_id = d.id
        WHERE n.id IN (223083, 223084, 223096, 223097, 223108, 223109)
          AND d.name IN ('PQ Time Phase 3 Bonus', 'PQ Time Phase 3 Bonus - Skullsmash')
          AND i.item_id = 25989 AND i.chance = 10.5) = 6;

INSERT INTO lootdrop (name)
SELECT drop_name FROM jan_pool WHERE drop_name NOT IN (SELECT name FROM lootdrop);

INSERT INTO lootdrop_entries (lootdrop_id, item_id, item_charges, equip_item, chance)
SELECT (SELECT MIN(id) FROM lootdrop WHERE name = p.drop_name), i.item_id, 1, 0, 100
FROM jan_item i JOIN jan_pool p ON p.pool_id = i.pool_id
WHERE true
ON CONFLICT (lootdrop_id, item_id) DO UPDATE SET chance = excluded.chance;

UPDATE jan_boss SET original_table_id =
  (SELECT loottable_id FROM npc_types WHERE id = jan_boss.npc_id);

INSERT INTO loottable (name, mincash, maxcash, avgcoin, done, min_expansion,
  max_expansion, content_flags, content_flags_disabled)
SELECT 'PQ Jan Time Catch-up NPC ' || b.npc_id, t.mincash, t.maxcash, t.avgcoin,
  t.done, t.min_expansion, t.max_expansion, t.content_flags, t.content_flags_disabled
FROM jan_boss b JOIN loottable t ON t.id = b.original_table_id
WHERE ('PQ Jan Time Catch-up NPC ' || b.npc_id) NOT IN (SELECT name FROM loottable)
ORDER BY b.npc_id;

UPDATE jan_boss SET bonus_table_id =
  (SELECT MIN(id) FROM loottable WHERE name = 'PQ Jan Time Catch-up NPC ' || jan_boss.npc_id);

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT b.bonus_table_id, e.lootdrop_id, e.multiplier, e.probability,
  e.droplimit, e.mindrop, e.multiplier_min
FROM jan_boss b JOIN loottable_entries e ON e.loottable_id = b.original_table_id
WHERE b.original_table_id <> b.bonus_table_id
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET multiplier = excluded.multiplier,
  probability = excluded.probability, droplimit = excluded.droplimit,
  mindrop = excluded.mindrop, multiplier_min = excluded.multiplier_min;

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT b.bonus_table_id, (SELECT MIN(id) FROM lootdrop WHERE name = p.drop_name),
  1, b.probability, 1, 1, 0
FROM jan_boss b JOIN jan_pool p ON p.pool_id = b.pool_id
WHERE true
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET multiplier = excluded.multiplier,
  probability = excluded.probability, droplimit = excluded.droplimit,
  mindrop = excluded.mindrop, multiplier_min = excluded.multiplier_min;

-- Thematic and Elemental armor rolls (25% each, one item per success).
CREATE TEMP TABLE jan_theme_pool (pool_id INTEGER PRIMARY KEY, drop_name TEXT NOT NULL);
INSERT INTO jan_theme_pool VALUES
  (1, 'PQ Jan Time Theme - Water'), (2, 'PQ Jan Time Theme - Earth'),
  (3, 'PQ Jan Time Theme - Fire'), (4, 'PQ Jan Time Theme - Undead Ring'),
  (5, 'PQ Jan Time Theme - Tier 3 Zek'), (6, 'PQ Jan Time Theme - Torch of Lxvanvom'),
  (7, 'PQ Jan Time Theme - Mystical Arbitor'), (9, 'PQ Jan Time Theme - Terris'),
  (10, 'PQ Jan Time Theme - Saryrn'), (11, 'PQ Xegony Event Mini Loot'),
  (12, 'PQ Jan Time Theme - Elemental Armor');

CREATE TEMP TABLE jan_theme_item (pool_id INTEGER NOT NULL, item_id INTEGER NOT NULL,
  PRIMARY KEY (pool_id, item_id));
INSERT INTO jan_theme_item (pool_id, item_id) VALUES
  (1, 24774), (1, 27272), (1, 22990), (1, 10945), (1, 16605), (1, 27994),
  (1, 9488), (1, 10654),
  (2, 16158), (2, 15002), (2, 20621), (2, 24879), (2, 11402), (2, 24695),
  (2, 10137), (2, 24585),
  (3, 20507), (3, 15814), (3, 12082), (3, 7767),
  (4, 7770), (4, 24576), (4, 19082), (4, 27815), (4, 15806), (4, 10127),
  (4, 10241), (4, 15804), (4, 24647), (4, 19079), (4, 15844), (4, 8773),
  (4, 26087), (4, 9485), (4, 11019), (4, 9463), (4, 4118), (4, 27407),
  (4, 9469), (4, 9436), (4, 13684), (4, 20623), (4, 26865), (4, 21866),
  (4, 22982), (4, 15843), (4, 15873), (4, 5975),
  (5, 26739), (5, 7770), (5, 19082), (5, 22907), (5, 15872), (5, 9485),
  (5, 22879), (5, 7768), (5, 9436), (5, 25228), (5, 5797), (5, 7771),
  (5, 9483), (5, 5975), (5, 27989),
  (7, 27290), (7, 15840), (7, 3223),
  (9, 10127), (9, 15844), (9, 11019), (9, 9463), (9, 13684),
  (10, 15806), (10, 26087), (10, 4118), (10, 27407), (10, 22982), (10, 15843),
  (6, 21893),
  (12, 16362), (12, 16364), (12, 16365), (12, 16366), (12, 16367),
  (12, 16368), (12, 16369), (12, 16370), (12, 16371), (12, 16372),
  (12, 16373), (12, 16374), (12, 16376), (12, 16378), (12, 16379),
  (12, 16380), (12, 16381), (12, 16382), (12, 16383), (12, 16385),
  (12, 16386), (12, 16387), (12, 16388), (12, 16389);

SELECT (SELECT COUNT(*) = COUNT(i.id) FROM jan_theme_item t
        LEFT JOIN items i ON i.id = t.item_id AND i.slots <> 0 AND i.itemtype <> 27
        WHERE t.pool_id <> 12);
SELECT (SELECT COUNT(DISTINCT t.item_id) FROM jan_theme_item t
        JOIN items i ON i.id = t.item_id WHERE t.pool_id = 12) = 24;
SELECT (SELECT COUNT(*) FROM lootdrop d JOIN lootdrop_entries e ON e.lootdrop_id = d.id
        WHERE d.name = 'PQ Xegony Event Mini Loot') = 12;

INSERT INTO lootdrop (name)
SELECT drop_name FROM jan_theme_pool
WHERE pool_id <> 11 AND drop_name NOT IN (SELECT name FROM lootdrop);

INSERT INTO lootdrop_entries (lootdrop_id, item_id, item_charges, equip_item, chance)
SELECT (SELECT MIN(id) FROM lootdrop WHERE name = p.drop_name), i.item_id, 1, 0, 100
FROM jan_theme_item i JOIN jan_theme_pool p ON p.pool_id = i.pool_id
WHERE p.pool_id <> 11
ON CONFLICT (lootdrop_id, item_id) DO UPDATE SET chance = excluded.chance;

CREATE TEMP TABLE jan_theme_boss (npc_id INTEGER NOT NULL, pool_id INTEGER NOT NULL,
  PRIMARY KEY (npc_id, pool_id));
INSERT INTO jan_theme_boss (npc_id, pool_id) VALUES
  (223037, 1), (223032, 7), (223018, 3), (223029, 4), (223044, 11), (223075, 11),
  (223072, 2), (223074, 10), (223073, 10), (223076, 9),
  (223084, 5), (223083, 5), (223090, 6), (223091, 6), (223096, 5), (223097, 5),
  (223101, 12), (223105, 12), (223109, 5), (223108, 5), (223115, 12), (223116, 12),
  (223124, 12), (223123, 12), (223132, 12), (223131, 12),
  (223037, 12), (223032, 12), (223018, 12), (223044, 12), (223072, 12),
  (223073, 12), (223074, 12), (223075, 12), (223076, 12);

SELECT (SELECT COUNT(*) FROM jan_theme_boss b JOIN jan_boss base ON base.npc_id = b.npc_id) = 35;

INSERT INTO loottable_entries (loottable_id, lootdrop_id, multiplier,
  probability, droplimit, mindrop, multiplier_min)
SELECT base.bonus_table_id, (SELECT MIN(id) FROM lootdrop WHERE name = p.drop_name),
  1, 25, 1, 1, 0
FROM jan_theme_boss b
JOIN jan_boss base ON base.npc_id = b.npc_id
JOIN jan_theme_pool p ON p.pool_id = b.pool_id
WHERE true
ON CONFLICT (loottable_id, lootdrop_id) DO UPDATE SET multiplier = excluded.multiplier,
  probability = excluded.probability, droplimit = excluded.droplimit,
  mindrop = excluded.mindrop, multiplier_min = excluded.multiplier_min;

UPDATE npc_types SET loottable_id =
  (SELECT bonus_table_id FROM jan_boss WHERE jan_boss.npc_id = npc_types.id)
WHERE id IN (SELECT npc_id FROM jan_boss)
  AND loottable_id = (SELECT original_table_id FROM jan_boss WHERE jan_boss.npc_id = npc_types.id);

SELECT (SELECT COUNT(*) FROM jan_boss b JOIN npc_types n ON n.id = b.npc_id
        WHERE n.loottable_id = b.bonus_table_id) = 26;

DROP TABLE jan_theme_boss;
DROP TABLE jan_theme_item;
DROP TABLE jan_theme_pool;
DROP TABLE jan_boss;
DROP TABLE jan_item;
DROP TABLE jan_pool;
