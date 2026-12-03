---
title: File storage
description: Keep uploads and other files in buckets on your own Cloudflare R2 account.
---

Files that an app writes to its own disk are gone at the next deploy. A bucket keeps them. Pier makes buckets in your Cloudflare R2 account and gives your app the keys.

## Connect Cloudflare once

The owner does this one time for the whole server. R2 has a free tier, and Cloudflare bills you for anything over it.

1. **Turn on R2**

   In Cloudflare, open **Storage & databases**, then **R2 Object Storage**. Opening it once is enough.

2. **Make a token**

   Go to **Manage account**, then **Account API tokens**, **Create token**, **Start from scratch**. Give it these permissions on the entire account:

   - **Workers R2 Storage: Edit**
   - **Account API Tokens: Edit**

   If your base domain is on Cloudflare, add a second policy for **All domains** with **Zone: Read** and **DNS: Edit**. Public files then get an address under your own domain.

3. **Give it to Pier**

   In Pier, open **Integrations**, then **Cloudflare R2**. Paste the token and your account ID, and press **Connect**. The account ID is on the R2 overview page, under **Account Details**.

## Add a bucket

```sh
pier storage add files            # private
pier storage add media --public   # anyone can read it
```

Or press **Add bucket** in the project's **Storage** tab. The app gets the bucket's keys from its next deploy.

## Use it in your app

R2 works with any S3 client. The first bucket's variables start with `STORAGE_`, and later ones start with their own name, such as `MEDIA_`.

:::tabs
```js title="Node"
import { S3Client, PutObjectCommand } from '@aws-sdk/client-s3'

const s3 = new S3Client({
  region: process.env.STORAGE_REGION,
  endpoint: process.env.STORAGE_ENDPOINT,
  credentials: {
    accessKeyId: process.env.STORAGE_ACCESS_KEY_ID,
    secretAccessKey: process.env.STORAGE_SECRET_ACCESS_KEY,
  },
})

await s3.send(new PutObjectCommand({
  Bucket: process.env.STORAGE_BUCKET,
  Key: 'invoices/1.pdf',
  Body: data,
}))
```

```py title="Python"
import os, boto3

s3 = boto3.client(
    "s3",
    region_name="auto",
    endpoint_url=os.environ["STORAGE_ENDPOINT"],
    aws_access_key_id=os.environ["STORAGE_ACCESS_KEY_ID"],
    aws_secret_access_key=os.environ["STORAGE_SECRET_ACCESS_KEY"],
)

s3.put_object(Bucket=os.environ["STORAGE_BUCKET"], Key="invoices/1.pdf", Body=data)
```
:::

Each key opens its own bucket and no other.

## Public and private files

| Bucket | How a browser gets a file |
| --- | --- |
| Public | At `MEDIA_PUBLIC_URL`, a slash, and the file's name. Cloudflare serves it. |
| Private | Through a link that your app signs and that stops working after a while. S3 clients call it a presigned URL. |

Public files are at an address under your base domain if it's on Cloudflare in the same account. Otherwise they get an `r2.dev` address, which Cloudflare slows down when it's busy. Use that for testing.

## Keep previews' files apart

The first bucket serves production and previews. To give previews their own:

```sh
pier storage link files --env production
pier storage add test --env preview --prefix STORAGE
```

## Look at the files

The **Storage** tab shows a bucket like a folder. You can upload, delete, and open images, video, audio and PDFs there. From a terminal:

```sh
pier storage ls media/brand
pier storage put ./logo.png media/brand/
pier storage get files/invoices/1.pdf
pier storage env files              # its variables, for a local .env file
```

## Delete a bucket

> Careful: Deleting a bucket, or the project it belongs to, deletes every file in it. There's no backup.

```sh
pier storage rm test --yes
```
