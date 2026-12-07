-- Early buys are not read any more, and the rows kept from when they were
-- held other people's wallet addresses. They are deleted; the table stays
-- empty for the code that still names it.
delete from early_buys;
