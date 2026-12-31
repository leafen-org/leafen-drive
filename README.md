<p align="center"><img src="assets/icon.png" alt="Leafen Drive" width="112"></p>

<h1 align="center">Leafen Drive</h1>

<p align="center"><b>The open-source Google Drive alternative.</b><br>
Made to let you bring your Google Drive and keep using it the way you do now.</p>

<p align="center"><sub>Version 0.11.1 · comes with Leafen 1.0.2</sub></p>

<p align="center">
  <a href="https://leafen.org"><b>Download</b></a> ·
  <a href="#get-started">Get started</a> ·
  <a href="#moving-from-google-drive">Move from Google Drive</a> ·
  <a href="https://github.com/leafen-org/leafen/blob/main/docs/guide/drive.md">Guide</a>
</p>

<p align="center"><img src="assets/tour.webp" alt="The drive in use: a list of folders and of Word, PowerPoint, Excel and Hangul files, a spreadsheet dragged into the Finance folder, and that folder opened with the spreadsheet inside" width="800"></p>

## Why Leafen Drive?

📁 **You already know how to use it.**<br>
A drive for each person, shared drives for each team, and a share window that says who can open what.

🔓 **No paid plan.**<br>
Every feature is free and open source, enterprise ones like data protection rules included.

🚚 **What you have comes with you.**<br>
Drop a folder with everything inside it, or give it the ZIP from Google Takeout. [How to move](#moving-from-google-drive)

📄 **Your files stay the files they were.**<br>
Nothing is converted: Word, Excel and PowerPoint files keep their own formats, and other programs open them as before.

🔎 **It finds the words inside them.**<br>
Search reads documents, spreadsheets, presentations and PDFs.

🏠 **They stay in your hands.**<br>
The files are on the disk of a computer or a server of your own.

## Get started

Leafen Drive comes with Leafen, which signs people in and keeps their data. Get the desktop app from [leafen.org](https://leafen.org), or run a server with Docker:

```sh
curl -fsSLO https://raw.githubusercontent.com/leafen-org/leafen/main/compose.yaml
docker compose up -d
docker compose exec leafen leafen setup link
```

The last line prints the address to open. Press **Drive** on the start screen, then **Turn on**. More is in the [install guide](https://github.com/leafen-org/leafen/blob/main/docs/install.md).

## What is Leafen?

<p align="center"><picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/whole-work-dark.webp">
  <img src="assets/whole-work-light.webp" alt="Leafen at the top, and its apps below it: Pages, Messenger, Drive, Office, File Collection, Team Quiz, Approvals and Daily Briefing. Under them, faint, five being made: Calendar, Booking, Monitoring, Web Alerts and Signage" width="760">
</picture></p>

Every kind of app, in one place you run yourself: notes, chat, files and documents. One account opens them all, for you alone or for a whole company. Your AI agents work in them too, and every feature is free.

<p align="center">
  <a href="https://github.com/leafen-org/leafen">Pages</a> ·
  <a href="https://github.com/leafen-org/leafen-messenger">Messenger</a> ·
  <b>Drive</b> ·
  <a href="https://github.com/leafen-org/leafen-office">Office</a> ·
  <a href="https://github.com/leafen-org/apps"><b>All the apps</b></a><br>
  <sub>A new server starts with Pages. Turn on the others from its start screen. The faint ones are being made.</sub>
</p>

## See it in use

### Bring your files

Drop a folder on the list and it uploads with the folders inside it. Word, Excel and PowerPoint files, PDFs and pictures keep their names and formats.

<p align="center"><img src="assets/bring.webp" alt="A folder is dragged from the computer onto My Drive, its upload counts to the end, and the folder opens to show a subfolder, pictures, a PDF and Word, PowerPoint and Excel files" width="800"></p>

### See a file before you open it

Pictures, videos, PDFs, text, archives and Word, Excel, PowerPoint and Hangul files show over the list, and the arrow keys go to the next one.

<p align="center"><img src="assets/preview.webp" alt="In a folder shown as a grid, a picture of a clay vase opens over the list, then the arrow key brings a PDF catalog and a Word document" width="800"></p>

### Share with the people you mean

Viewer, commenter or editor, for a person or a group. Someone without an account gets an invitation, and general access decides whether the link opens for anyone else.

<p align="center"><img src="assets/share.webp" alt="In the share window of a folder, a colleague is added as a commenter, and the window opened again lists her under people with access" width="800"></p>

## What it does

- **Shared drives.** The files belong to the team, not to one person, with five roles from manager to viewer.
- **Search inside files.** It finds the words in documents, spreadsheets, presentations, Hangul files and PDFs.
- **Back to an earlier time.** Files keep their earlier versions, and many files at once can go back to how they were, up to 25 days.
- **In Finder and Explorer.** My Drive and shared drives attach as a network drive ([File apps](https://github.com/leafen-org/leafen/blob/main/docs/guide/file-apps.md)).
- **For administrators.** Sharing and data protection rules, retention and holds, storage limits.
- **58 languages,** in light and dark.

## An API in Google Drive's shape

The drive answers Google Drive API v3 requests at `/drive/v3/`, with uploads at `/upload/drive/v3/`.

```sh
curl -H "Authorization: Bearer $LEAFEN_TOKEN" "https://your-server/drive/v3/files?pageSize=10"
```

Which keys it takes and what it answers are in [For agents and the API](https://github.com/leafen-org/leafen/blob/main/docs/guide/drive.md#for-agents-and-the-api). An AI agent connects over [MCP](https://github.com/leafen-org/leafen/blob/main/MCP.md), as you and with your rights.

## Moving from Google Drive

1. Ask [Google Takeout](https://takeout.google.com) for your Drive, and download the ZIP.
2. In the drive here, press **New** › **Import** and give it the ZIP.

An administrator can bring in everyone's files and shared drives at once, from the admin console. [How to move](https://github.com/leafen-org/leafen/blob/main/docs/guide/drive.md)

## What it doesn't do

- **No sync app.** On a computer it is a network drive.
- **No AI and no text recognition.** Search doesn't read the words in a picture or a scanned page.

What works differently from Google Drive on purpose, and why, is in [Differences](https://github.com/leafen-org/leafen/blob/main/docs/guide/differences-from-google-workspace.md).

## Questions

<details>
<summary>Do my files stay the files they were?</summary>

Yes. Nothing is converted: Word, Excel, PowerPoint and Hangul files stay in their own formats, and other programs open them as before.

</details>

<details>
<summary>What becomes of my Google Docs and Sheets?</summary>

Google Takeout turns them into Word, Excel and PowerPoint files unless you choose another format there, and those come in. A formula or a font can change as Google converts them, so look over the ones that matter. Forms, Drawings and Sites aren't part of Leafen.

</details>

<details>
<summary>What happens to the files of someone who leaves?</summary>

What is in a shared drive belongs to the team and stays. For files in someone's own drive, **Transfer ownership** passes them to a person they are shared with.

</details>

<details>
<summary>Can someone without an account open a file?</summary>

Yes, if you let them. They get an invitation by mail, or you open the file's link to anyone who has it.

</details>

## Report a problem

Tell us in [Leafen's issues](https://github.com/leafen-org/leafen/issues): the drive's are kept there too. The agent you use can [write the report with you](https://github.com/leafen-org/leafen/blob/main/docs/bug-reports.md).

## Work on it

Leafen Drive is built inside [Leafen](https://github.com/leafen-org/leafen), as part of the one program Leafen is. You need git, Go 1.27 and Node.js 22.12 or later. Get Leafen, and its `scripts/apps.sh` puts this repository in the folder `leafen-drive/` there:

```sh
git clone https://github.com/leafen-org/leafen.git
cd leafen
sh scripts/apps.sh
```

Change it in that folder, and build and test it from Leafen's top folder:

```sh
npm --prefix web ci --ignore-scripts
npm --prefix leafen-drive/drive-web ci --ignore-scripts
npm --prefix leafen-drive/drive-web run build
go vet leafen.org/leafen/leafen-drive/...
go test leafen.org/leafen/leafen-drive/...
```

- `drive/`: the server's part, in Go; the office's files are opened and saved here too
- `drive-web/`: the screens, in React
- `contracts/`: what the server and the screens say to each other, which both sides' types are generated from

What the apps share is in Leafen: `shared-web/` for the screens and `internal/` for the server. Building the whole program, committing a change here, and which commit of this repository goes with which Leafen are in Leafen's [development guide](https://github.com/leafen-org/leafen/blob/main/docs/development.md#the-messenger-the-drive-and-the-office); how to send a change is in its [contributing guide](https://github.com/leafen-org/leafen/blob/main/CONTRIBUTING.md).

## License

Leafen Drive is [AGPL-3.0-only](https://github.com/leafen-org/leafen-drive/blob/main/LICENSE), as Leafen is. The connection contracts (`contracts/`) are Apache-2.0, and [NOTICE](https://github.com/leafen-org/leafen-drive/blob/main/NOTICE) lists what is others' work.

<sub>Google Drive is a product we respect, and a trademark of Google LLC. Leafen Drive is part of an independent open source project with no affiliation with, sponsorship by or endorsement from its owner; the name is used only to describe the way of working Leafen Drive carries on. The people and the company in the pictures are made up.</sub>
