SELECT link.albumId, tag.name
FROM Album_Tags AS link
JOIN tags AS tag ON tag.id = link.tagId
ORDER BY link.albumId, link.createdAt, link.tagId;
