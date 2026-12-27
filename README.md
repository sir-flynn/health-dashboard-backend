# Health dashboard API

A private gym log for one person. The phone site and this API run in your own AWS account, so your training and health data stay with you. The site is in [health-dashboard-frontend](https://github.com/sir-flynn/health-dashboard-frontend), with screenshots. There is no account to make. A site code, stored in `~/.config/health-dashboard/pin`, is entered once per phone and then remembered.

- Machines use the real pins on their stack (`weights`).
- `per_side` is the plates on each side. `barKg` is added for the total only when the bar is known.
- Exercises that share a `swapGroup` can replace each other in a session. Each keeps its own weight.
- The first lift for each `warmGroup` in a session gets lighter sets, worked out from the working weight.

## How a log changes the plan

Every set is rated by reps left in reserve (0 to 4, where 4 means four or more). All sets at 3+ is easy, any set at 0 is hard, anything else is solid. Only sets at the working weight count.

- Easy moves up one pin or increment. If that jump is over 15%, every set has to reach the top of the range first.
- Solid holds the weight and adds a rep, unless every set is at the top of the range.
- Hard below the range drops one step.
- A rough day never adds weight.
- Rest is learned from how much came back in the rest really taken, and moves by 30 seconds at most. It is never cut after a lift where a set missed its target. Only sets run by the pacer count.
- A plank gains 5 seconds when every set holds. At 60 seconds it moves to a harder version.

## Apple Health

`POST /api/apple-health/sync` takes readings from the phone, either from the Health export file that the app reads or from a Shortcut. It matches them to sessions by time and drops the rest, apart from runs.

Runs come from `internal/run`. The Shortcut sends walking and running distance, and runs are found in it by speed. The Health export has the exact figures, and those win. Only the date, distance and time of each run are kept. The debrief mentions a run only when it was longer or faster than usual, shortly before leg lifts.

- A session runs from its start to its last rated set, or the last saved exercise for older sessions. The Finish button only counts when neither is known, because it is sometimes pressed hours later.
- A watch workout belongs to a session when at least half of the shorter one overlaps. Old sessions with only a date need strength training on that day.
- Sending the same readings twice changes nothing.
- The Shortcut sends `X-Sync-Key`, which can only add health readings. Its body is one block of text under headings, read by `internal/heart/report.go`. It is worked out from the origin secret and the site code, so changing either changes the key.
- `DELETE /api/sessions/{id}/heart` removes what was added to one session.
- Readings are stored under `HEART` in the table, and a short summary is kept on the session.
- Heart rate is lined up with a set only when the pacer recorded its start and end. Otherwise the set carries a `doubt` of `times`, `readings` or `rest`, and no figure.

### The debrief

`internal/debrief` reads a finished workout. It puts how hard the sets were next to the health readings, the rests taken, the last time each lift was done, and the last three sessions of the same gym day.

`compare.go` compares a session with the middle of the ten before it, once there are three. Each measure has a weight, and nothing here ever changes a working weight.

- Sleep and recovery between sets count most, then average heart rate.
- Resting heart rate and body weight count less. Body weight only counts when the session has pull-ups.
- Session length and active energy count least. They can only add to something else, because watch calorie estimates are poor for lifting.

## Review the notes

```sh
AWS_REGION=eu-west-1 TABLE_NAME=health-dashboard go run ./cmd/review -n 6
```

Prints recent sessions with sets, reps left, pulse and notes. It only reads.

## Try it on your computer

You need Go 1.26, and Node 24 for the frontend. No AWS account is needed.

```sh
make demo
```

This starts the API on port 8080 with five weeks of made-up training. Then start the frontend from its own repo with `npm ci` and `npm run dev`, open http://127.0.0.1:5173 and use the code `local-dev`. Nothing is saved when you stop it. If port 8080 is taken, use `PORT=8090 make demo` here and `API_PORT=8090 npm run dev` there.

For an empty log with the starter plan, use `STORE=memory go run ./cmd/api`.

## Run your own copy

You need an AWS account, the AWS CLI signed in to it, and Go 1.26, Node 24, Python 3.9 or newer and `zip`. AWS charges your account for what you use. The web firewall has a fixed monthly charge even when nobody uses the site, so check the current prices first. On the AWS free plan the account closes after six months, or sooner if its credits run out, and AWS deletes its data 90 days later. Upgrade before then to keep your log.

For a new account, choose [Sign up for AWS (advanced)](https://docs.aws.amazon.com/accounts/latest/reference/sign-up-for-aws.html). The simpler new sign-up keeps you to one region that AWS picks, and its rules block the CloudFormation steps this setup needs in us-east-1.

These steps have been followed from scratch in an existing AWS account, but not in a brand new one yet. If something fails, see [If the first deploy fails](#if-the-first-deploy-fails).

1. In this repo, run `./scripts/deploy.sh`.
2. In the frontend repo, run `npm ci` and then `./scripts/deploy-site.sh`.
3. Open the address that step 1 printed, and enter the site code from `~/.config/health-dashboard/pin`. The frontend README shows how to give it an icon on your phone.

Step 1 works without any settings. To change something, create `~/.config/health-dashboard/settings.env` before you start. Every line is optional:

```sh
REGION=eu-west-1
TIME_ZONE=Europe/London
# Your own web address. It needs a public Route 53 hosted zone in the same account, already in use by your registrar.
DOMAIN_NAME=gym.example.com
HOSTED_ZONE_ID=
# Both default to a name with your account number in it.
SITE_BUCKET=
ARTIFACT_BUCKET=
# Limits how many copies of the API run at once, such as 5. New AWS accounts may be too small for it.
RESERVED_CONCURRENCY=
```

`REGION` defaults to `eu-west-1` and `TIME_ZONE` to UTC. The time zone decides which day it is. Do not change `REGION` or the bucket names later: your data stays where it was first set up.

The certificate and a per-IP rate limit go in us-east-1, because CloudFront needs them there. CloudFront adds a header the API requires, so the API does not answer on its own address. The site code and that header secret stay in `~/.config/health-dashboard/`.

### Your own plan

A new table gets the starter plan in `internal/seeddata/programme.json`, and a stored plan is never touched by it. To use your own, copy that file to `~/.config/health-dashboard/programme.json`, edit it and deploy with a higher `version`. The week needs all seven days, each once. Write weights in kg: a log in pounds converts them. The new plan is merged in and keeps the weights, reps and hold times training has moved. Workouts, days and lifts changed in the app stay as they are. Lifts that a newer plan leaves out stay in the app with their weights.

### If the first deploy fails

CloudFormation cannot update a stack whose first deploy failed, so it says `ROLLBACK_COMPLETE` each time you try again. In the CloudFormation console, open the stack that the error names and read its events for the cause. It is `health-dashboard` in your region, or `health-dashboard-waf` or `health-dashboard-cert` in us-east-1. Common causes are a wrong `HOSTED_ZONE_ID`, a new AWS account that is not verified for CloudFront yet, `RESERVED_CONCURRENCY` set too high, and a DNS record that already exists at your address. Fix it, delete that stack and run step 1 again. Only do this when the first deploy never worked, because by then there is nothing in the log to lose.

With your own address, step 1 waits until the certificate is confirmed through DNS. If it never finishes, check that your registrar uses the name servers of the hosted zone.

### Updating

Keep a private copy of `~/.config/health-dashboard/`. It holds the site code, a secret and your settings. Deploying without it, such as from another computer, makes a new code and drops your own address.

Pull both repos, then run step 1 and step 2 again, in that order. The table can be restored to any moment in the last 35 days from the DynamoDB console, but only as a new table, and the app only reads the one called `health-dashboard`. To go back, follow these steps. The first two have been tried, and the rest come from the AWS documentation:

1. Restore to another name, and check that your log is in it.
2. Make an on-demand backup of that new table, and wait until it is available.
3. Restore the backup to a spare name first, then delete that spare table. Some company accounts block this, and you need to know before the next step. If it is blocked, stop here: `health-dashboard` is still in place.
4. Delete `health-dashboard`, then restore the backup under that name, with its index.
5. Turn point-in-time recovery on again.
6. Once the app shows your log, delete the table from step 1 and the backup from step 2.

To keep a copy of your own as well, with your region:

```sh
(umask 077; aws dynamodb scan --table-name health-dashboard --region eu-west-1 --output json > ~/.config/health-dashboard/backup.json)
```

It holds your health data, so keep it private and out of the repo.

### Changing the site code

Do this if someone else may have seen the code, or if it has fewer than 12 digits. Delete `~/.config/health-dashboard/pin` and run step 1, which makes a new one. Enter it on your phone. The key for the Apple Health Shortcut changes too, so copy the new one from the Apple Health page.

### Removing your copy

This deletes your log, and AWS keeps charging for the firewall until its stack is gone. Make a copy first if you want one.

1. Empty the site bucket, then delete the `health-dashboard` stack in your region.
2. Delete the `health-dashboard` table, and any table or backup you made while restoring. The first is kept on purpose when the stack goes. AWS keeps a free backup of it for 35 days, which can still be restored, and then deletes that too.
3. In us-east-1, delete the `health-dashboard-waf` stack, and `health-dashboard-cert` if you used your own address.
4. Empty and delete the artifact bucket. Both bucket names end in your account number unless you chose them.
5. With your own address, delete the certificate's validation record from the hosted zone. The zone has its own monthly charge.
6. If you made a copy of your log, move `backup.json` out of `~/.config/health-dashboard/`. Then delete that folder, and the Shortcut on your phone.

## Not medical advice

This is a personal training log, not a coach or a medical device. Its suggestions come from simple rules and what you type in. Check with a doctor before you start if you have an injury or a health condition, and stop if something hurts.

## Licence

MIT, see [LICENSE](LICENSE).
