-- The two provinces with an established English spelling now use it. Rules stored
-- with the old spelling keep working: they are canonicalized before use.
UPDATE users SET city = 'Istanbul' WHERE city = 'İstanbul';
UPDATE users SET city = 'Izmir' WHERE city = 'İzmir';
