# Running Saline on Kubernetes

The chart in `chart/` runs the API, the embedding server and Postgres. Only the API
may reach the other two, and it may only read the database. Before an API pod starts,
it brings the tables up to date.

`terraform/` describes the AWS side: one server with 2 CPUs and 8 GB of memory that
runs [k3s](https://k3s.io), its network, a place for images and database copies, and
a budget alert. Nothing is deployed yet.

## Try it locally

You need Docker, [kind](https://kind.sigs.k8s.io), Helm and kubectl.

```sh
docker build -f deploy/saline.Dockerfile -t saline:dev .
docker build -f deploy/embeddings.Dockerfile -t saline-embeddings:dev .   # downloads 0.6 GB
kind create cluster --name saline
kind load docker-image saline:dev saline-embeddings:dev --name saline
kubectl apply -f deploy/local/secret.yaml
helm install saline deploy/chart --wait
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

With 1,048 papers, Argo CD, and the cluster held to 2 cores of an M5 Max. A small
cloud server has slower cores.

| | |
|---|---|
| Search, one at a time | 353 ms (161 ms for statements only) |
| Most searches per second | 4.0 (6.8 for statements only) |
| Memory | 3.4 GB, with Kubernetes and Argo CD |
| Database on disk | 1.8 GB, loaded in 74 s |
| Failed requests during an update of the API | 0 of 89 |
| Failed requests while the embedding server was gone | 0 of 42, by keywords only |
| Failed requests while the database restarted | 1 of 67 |

## AWS

One `t4g.large` costs about $55 a month in `us-east-1`, with its disk and address.
EKS with RDS and a load balancer would be about five times that.

- **No open ports** except 80 and 443. A shell goes through Session Manager.
- **No stored keys.** The server and GitHub Actions each take a role with only what
  they need. GitHub can push images from the main branch, and nothing else.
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

A new server has no CPU credits saved up, so let it use extra ones while it is set up.
**This starts costing money:**

```sh
terraform apply -var budget_email=you@example.com -var cpu_credits=unlimited
terraform apply -var budget_email=you@example.com        # afterwards, to cap the cost
```

`terraform test` checks the files without an AWS account.
