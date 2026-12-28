# Porting sheet: Volo.Abp.BlobStoring, .FileSystem, .Aws → `cairn/blobstoring`

- **Original**: `framework/src/Volo.Abp.BlobStoring`, `framework/src/Volo.Abp.BlobStoring.FileSystem`, `framework/src/Volo.Abp.BlobStoring.Aws` and their tests, `framework/test/<package>.Tests`, in `abpframework/abp`, tag 11.0.1
- **Serves**: images that users give, such as logos: small, each saved under a new versioned name, the old one deleted once the change is committed

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `IBlobContainer` | Adapted | `blobstoring.Container`, with `Save`, `Get`, `Exists` and `Delete`. Asked for: "saves, reads, checks and deletes blobs by name" |
| `SaveAsync(name, stream)`, `GetAsync`, and their byte array forms `SaveAsync(name, bytes)`, `GetAllBytesAsync` | Adapted | Only the byte slice form. abp-application-layer: bounded uploads as bytes |
| Saving over an existing blob fails, `BlobAlreadyExistsException` | Adapted | `ErrAlreadyExists`, a conflict. Patterns: `BusinessException` |
| `GetAsync` fails on a missing blob; `GetOrNullAsync`, `GetAllBytesOrNullAsync` return null | Adapted | One `Get`, which returns `ErrNotFound`, checked with `errors.Is`. Patterns: `BusinessException` |
| `ExistsAsync` | Kept | `Exists` |
| `DeleteAsync`: a missing blob is not an error | Kept | `Delete` |
| The boolean of `DeleteAsync`: whether the blob existed | Dropped | Nothing uses it, and S3 only gives it for one more request |
| `overrideExisting` | Dropped | Each content is saved under a new name, so that a rollback leaves the old one in place: nothing overwrites a blob |
| `IBlobContainer<TContainer>`, `[BlobContainerName]`, `DefaultContainer`, `IBlobContainerFactory`, `IBlobProviderSelector`, the ABP modules | Adapted | The host calls a provider's `NewContainer(config, name)` for each container and passes it to the module that uses it. Patterns: DI container |
| `IBlobProvider`, `BlobProviderBase`, `BlobProviderArgs` | Adapted | A provider implements `Container` itself. Patterns: base class inheritance, DI container |
| Names are required (`BlobProviderArgs`), and stay inside the container's folder (`DefaultBlobFilePathCalculator.CombineRelativePath`) | Adapted | `ValidateName` and `ValidateContainerName`, which every provider calls first: a rule for all of them, so that a name valid in development is valid in production (but for its length, below). Patterns: base class inheritance |
| `CancellationToken`, and the ambient one (`ICancellationTokenProvider`) when none is given | Adapted | The `ctx` of every method. Patterns: ambient state |
| `AbpBlobStoringOptions`, `BlobContainerConfiguration`, its fallback to the default container | Adapted | Each provider's `Config`. Patterns: `IOptions<T>` |
| `FileSystemBlobProvider`, `BasePath` | Adapted | `filesystem.Container`, on `os.Root`: `<BasePath>/<container>/<name>`. Asked for: "a file system provider" |
| `AppendContainerNameToBasePath = false` | Dropped | Two containers would share their blobs |
| Three tries of a file that cannot be opened (`RetryHelper`) | Dropped | They are for files locked by another program, which Windows does |
| `AwsBlobProvider` | Adapted | `s3.Container`, on aws-sdk-go-v2. Asked for: "The S3 provider uses aws-sdk-go-v2" |
| `ServiceURL`: another server than AWS, with path-style addressing, and checksums only where S3 requires them | Adapted | `Config.Endpoint`, always given, always so. Asked for: "path-style addressing" |
| `AccessKeyId`, `SecretAccessKey`, `Region` | Adapted | Fields of `s3.Config`, all required. Patterns: `IOptions<T>` |
| `ContainerName`: the bucket, by default one for each container; object key `host/<name>` | Adapted | `Config.Bucket`, shared by the containers; object key `<container>/<name>`. One bucket is enough: the key keeps the containers apart |
| `CreateContainerIfNotExists` | Dropped | Whoever deploys the application creates the bucket, so its key needs no right to do so |
| `UseCredentials`, profiles, temporary and federated credentials, their cache and encryption | Dropped | One access key is enough, as for Garage, which the tests run on |
| `DisablePayloadSigning` | Dropped | For Cloudflare R2 |
| Multipart and buffered uploads of streams that cannot be read twice, `LeaveOpenStreamWrapper` | Dropped | Blobs are byte slices |
| `IBlobNamingNormalizer` and its implementations | Dropped | They change bucket names, now written by the host, and file names for Windows |
| `IsMultiTenant`, the `host` and `tenants/<id>` folders | Dropped | Multi-tenancy is out of scope |
| Encryption (`UseEncryption`, `IBlobEncryptionCodec`, key providers, the chunked streams) | Dropped | No module needs it |
| Pipeline (`IBlobPipelineContributor`, `BlobPipelineContext`, `BlobPipelineScopeStream`) | Dropped | No module transforms a blob while storing it |
| `IBlobFilePathCalculator`, `IAwsBlobNameCalculator`, `IAmazonS3ClientFactory` | Dropped | They let an application replace parts of a provider; nothing needs it |

## Behaviour to reproduce

- What is saved is read back, for a name with an extension or folders too; saving over a blob fails and keeps the first content; a deleted blob is gone (`BlobContainer_Tests.cs`, run by every provider).
- Containers do not share their blobs, which ABP does with a folder or a bucket for each (`DefaultBlobFilePathCalculator.cs`, `AwsBlobProvider.cs`).
- An absolute name, or one with a `.` or `..` segment, is refused (`BlogFilePathCalculator_Tests.cs`, `FileSystemBlobContainer_Path_Tests.cs`).
- A folder is not a blob (`FileSystemBlobProvider.cs`: `File.Exists`).
- On S3, saving looks for the blob first, then writes (`AwsBlobProvider.cs`, `SaveAsync`).
- An incomplete configuration is an error (`DefaultAmazonS3ClientFactory.cs`, `FileSystemBlobProviderConfiguration.cs`).

## Differences a user of ABP would not expect

- **On S3, two simultaneous saves under one name may both succeed, the last one winning**, as in ABP, whose users may count on the exception. S3 has a conditional write, `If-None-Match`, but Garage v2.6.0 ignores it: 20 simultaneous conditional writes of one key all succeeded. Save each content under a name of its own. The file system provider lets one succeed.
- Names follow the same rule everywhere: valid UTF-8 segments separated by `/`, none empty. ABP's file system provider accepts `a//b`, and its S3 provider `../a`.
- A blob is held whole in memory: the caller bounds its size.
- Reading or checking fails when S3 refuses the request. ABP takes any S3 error for a missing blob, a wrong key included.
- A wrong configuration fails when the host builds the container, not at the first blob. The bucket itself is not checked: when it is missing, `Exists` returns false, as in ABP, and the other methods fail.
- With the file system, a name cannot be both a blob and the folder of another, even once that other blob is deleted: as in ABP, its folder stays. On S3 it can.
- Lengths are left to the provider, which returns an error: S3 takes keys of 1024 bytes, the container's name included, and Linux file systems usually segments of 255 bytes.
