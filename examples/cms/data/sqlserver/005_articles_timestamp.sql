IF COL_LENGTH('dbo.articles', 'created') IS NULL
    ALTER TABLE dbo.articles ADD created DATETIME2(0) NULL;
IF COL_LENGTH('dbo.articles', 'modified') IS NULL
    ALTER TABLE dbo.articles ADD modified DATETIME2(0) NULL;
