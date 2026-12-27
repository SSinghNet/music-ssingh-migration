SELECT link.albumId, artist.name
FROM Album_Artists AS link
JOIN artists AS artist ON artist.id = link.artistId
ORDER BY link.albumId, link.createdAt, link.artistId;
