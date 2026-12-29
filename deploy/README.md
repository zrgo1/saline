# Running Saline on Kubernetes

The chart in `chart/` runs the API, the embedding server and Postgres. Only the API
may reach the other two, and it may only read the database. Before an API pod starts,
it brings the tables up to date.

`terraform/` describes the AWS side: one server with 2 CPUs and 8 GB of memory that
runs [k3s](https://k3s.io), its network, a place for images and database copies, and
a budget alert. It runs at <https://saline.zrgo1.dev>.

## Try it locally

You need Docker, [kind](https://kind.sigs.k8s.io), Helm and kubectl.

```sh
docker build -f deploy/saline.Dockerfile -t saline:dev .
docker build -f deploy/embeddings.Dockerfile -t saline-embeddings:dev .   # downloads 0.6 GB
kind create cluster --name saline
kind load docker-image saline:dev saline-embeddings:dev --name saline
kubectl apply -f deploy/local/secret.yaml
helm install saline deploy/chart --wait --set web.enabled=false   # kind has no Traefik
```

Copy the papers from the database in `compose.yaml`, which has to be on the same
version:

```sh
docker compose exec -T postgres pg_dump -U saline --data-only --exclude-table=schema_migrations saline |
  kubectl exec -i saline-database-0 -- psql -q -U saline -d saline -v ON_ERROR_STOP=1 -1
kubectl exec saline-database-0 -- psql -U saline -d saline -c 'VACUUM ANALYZE'
kubectl port-forward service/saline-api 8080:80
```

Then open <http://localhost:8080/v1/search?q=word+attractors>. To remove everything:
`kind delete cluster --name saline`.

## Measured

On the AWS server, with 3,966 papers:

| | |
|---|---|
| Search with a few words, from outside | 0.2 s |
| Search with a full question, from outside | 0.6 s (0.5 s for statements only) |
| Searches per second, with a few words | 7 one after another, 5 with three at once |
| Failed requests while new papers were swapped in | 0 of 339, the slowest took 1.7 s |
| Failed requests while the database restarted | 0 of 388, the slowest took 7 s |
| Database on disk | 4.6 GB, or 2 GB as a copy in S3 |
| Memory | 2.7 GB of 7.8, and the rest caches files, which searches need |

Earlier, with 1,048 papers and a slower search:

| | |
|---|---|
| After long use, with no CPU credits left | two to three times slower |
| A normal visitor while another floods the site | 3 s for the first 20 seconds, then 1 s |
| A new server, from nothing to loaded papers | about 5 minutes |

On a local cluster, held to 2 cores of an M5 Max, also with 1,048 papers:

| | |
|---|---|
| Most searches per second | 4.0 (6.8 for statements only) |
| Memory | 3.4 GB, with Kubernetes and Argo CD |
| Database on disk | 1.2 GB, or 0.5 GB as a copy in S3 |
| Failed requests during an update of the API | 0 of 89 |
| Failed requests while the embedding server was gone | 0 of 42, by keywords only |
| Failed requests while the database restarted | 1 of 67 |
| Failed requests while new papers were swapped in | 2 of 269 |
| Failed requests during a broken release and its revert | 0 of 449 |

## AWS

One `t4g.large` costs about $55 a month in `us-east-1`, with its disk and address.
EKS with RDS and a load balancer would be about five times that.

- **No open ports** except 80 and 443. A shell goes through Session Manager.
- **No stored keys.** The server and GitHub Actions each take a role with only what
  they need. GitHub can push images from the main branch, and nothing else.
- **No root user** for daily work. `saline-release` can upload papers and run commands on
  the server. Elsewhere in AWS it can change nothing, and it needs MFA.
- **No passwords in Git or in Terraform's state.** Terraform makes them and puts them
  in Parameter Store, where the server reads them.
- **The server can be replaced.** `server.sh` sets it up from nothing, and the papers
  come from a copy in S3.
- **A busy server slows down** and does not cost extra, unless `cpu_credits` is set to
  `unlimited`.

Terraform keeps its state in a bucket, which has to exist first:

```sh
cd deploy/terraform
export AWS_REGION=us-east-1
bucket=saline-terraform-$(aws sts get-caller-identity --query Account --output text)
aws s3api create-bucket --bucket "$bucket"
aws s3api put-bucket-versioning --bucket "$bucket" --versioning-configuration Status=Enabled
terraform init -backend-config="bucket=$bucket" -backend-config="region=$AWS_REGION"
```

A new server, also one that replaces another, has no CPU credits saved up, so let it use extra ones while it is set up.
**This starts costing money:**

```sh
terraform apply -var budget_email=you@example.com -var cpu_credits=unlimited
terraform apply -var budget_email=you@example.com        # afterwards, to cap the cost
```

`terraform test` checks the files without an AWS account.

## Domain and limits

Without a domain, the site answers at the server's address over plain HTTP. To use
HTTPS:

1. Point the domain's A record at `terraform output address`, and wait until
   `dig +short DOMAIN` shows it.
2. Set `web.domain` in `chart/values.yaml` and push. Traefik then gets a certificate
   from Let's Encrypt, and renews it.

A first certificate that fails is not tried again until Traefik restarts:
`kubectl rollout restart -n kube-system deployment/traefik`.

Traefik also limits searches, API calls and MCP calls. The numbers are in
`chart/values.yaml`: 30 a minute for each address with bursts of 20, and 8 at once for
everyone, of which one address gets at most half. Anything more is refused with status
429. Files such as styles and fonts are not limited.

## Releases

Every push to `master` that passes its tests is released:

1. **GitHub Actions** builds the images whose files changed, and stops if one has a
   serious flaw that a newer package fixes. It pushes the rest to ECR.
2. It commits the chart and the image tags to the `production` branch.
3. **Argo CD** on the server sees the commit within a few minutes and updates the
   cluster. A pod that does not start gets no traffic, and the old ones stay.

To undo a release, revert its commit on `production`. The next push to `master`
releases again, so fix the cause there first.

This needs setting up once, after `terraform apply`:

```sh
# Lets GitHub Actions use AWS
gh variable set AWS_REGION --body us-east-1
gh variable set AWS_ROLE --body "$(terraform output -raw github_role)"
```

While the repository is private, Argo CD also needs a key that can only read it. Make
it before `terraform apply`, because a new server looks for it once:

```sh
ssh-keygen -t ed25519 -N '' -C saline-argocd -f deploy-key
gh repo deploy-key add deploy-key.pub --title "Argo CD"
aws ssm put-parameter --name /saline/github/deploy-key --type SecureString --value file://deploy-key
rm deploy-key deploy-key.pub
```

## Papers

The server never downloads from arXiv. Index papers on your own machine, then upload
the finished database as `saline-release`, whose password and MFA device you set once
in the IAM console:

```sh
export AWS_PROFILE=saline-release
aws login
docker compose exec -T postgres pg_dump -U saline -Fc saline |
  aws s3 cp - "s3://saline-database-$(aws sts get-caller-identity --query Account --output text)/saline.dump"
```

The server looks for a new copy every five minutes, loads it next to the old one, and
swaps them. Old copies stay in S3 for 30 days.
