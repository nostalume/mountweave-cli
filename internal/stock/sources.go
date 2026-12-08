package stock

import (
	"encoding/json"

	core "github.com/nostalume/mountweave"
	localsource "github.com/nostalume/mountweave-cli/cli/source/local"
	davsource "github.com/nostalume/mountweave-cli/cli/source/webdav"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
)

var builtinSources = func() []cliapp.Source {
	webdav := davsource.Source()
	dav, _ := cliapp.ConnectionFor(webdav, "")
	aliWebsite := aliPanWebsiteRoute()
	aliOpen := cliapp.SourceRoute(guideAliPan, prepareAliPan).WithManaged(aliPanAuthorization)
	dav123 := dav.Route.WithReview("123 WebDAV")
	baiduOpen := cliapp.SourceRoute(guideBaidu, prepareBaidu).WithReview("Baidu Open")
	open123 := cliapp.SourceRoute(guide123, prepare123).WithManaged(pan123Authorization).WithReview("123 Open")
	open115 := cliapp.SourceRoute(guideAccountFolder, prepare115).WithManaged(pan115Authorization).WithReview("115 Open")
	guangyaOpen := cliapp.SourceRoute(guideGuangya, prepareGuangya).WithReview("Guangya Pan Open")
	azure := cliapp.SourceRoute(guideAzure, prepareAzure)
	azure.DefaultNamespace = core.KeyNamespace
	return []cliapp.Source{
		localsource.Source(),
		webdav,
		cliapp.ServiceSource("alipan", "Aliyun Drive (阿里云盘)",
			cliapp.SourceConnection{Method: "website", Route: &aliWebsite, Label: "Website sign-in"},
			cliapp.SourceConnection{Method: "open", Route: &aliOpen, Label: "Scan with an approved app ID (access by scope)"}),
		cliapp.ServiceSource("pan123", "123 Cloud Drive (123云盘)",
			cliapp.SourceConnection{Method: "website", Route: pan123WebsiteRoute(), Label: "Website sign-in"},
			cliapp.SourceConnection{Method: "webdav", Route: &dav123, Label: "WebDAV with an app password",
				SetupHint: "Need an app password? Open Tools > Third-party mounting.\n  https://yun.123pan.cn/",
				Defaults:  json.RawMessage(`{"root_url":"https://webdav.123pan.cn/webdav/"}`)},
			cliapp.SourceConnection{Method: "open", Route: &open123, Label: "Open API"}),
		cliapp.ServiceSource("febbox", "FEB (FebBox)", cliapp.SourceConnection{Route: dav.Route,
			SetupHint: "Need a WebDAV account? Open Settings > WebDAV.\n  https://www.febbox.com/console"}),
		cliapp.ServiceSource("bluedisk", "BlueDisk (小蓝云盘)", cliapp.SourceConnection{Route: dav.Route,
			SetupHint: "Create a WebDAV account in BlueDisk and use the issued connection details.\n  https://www.lansod.cn/"}),
		cliapp.ServiceSource("qicaiyun", "Qicai Cloud (七彩云网盘)", cliapp.SourceConnection{Route: dav.Route,
			SetupHint: "Use the WebDAV address, username and password from your Qicai Cloud account.\n  https://www.06dn.com/docs/webdav/"}),
		cliapp.ServiceSource("nutstore", "Nutstore (坚果云)", cliapp.SourceConnection{Route: dav.Route,
			Defaults: json.RawMessage(`{"root_url":"https://dav.jianguoyun.com/dav/"}`)}),
		cliapp.SingleSource(cliapp.MobilePanSource, "China Mobile Cloud (移动云盘)", mobilePanWebsiteRoute()),
		cliapp.SingleSource(cliapp.UcSource, "UC Cloud Drive (UC网盘)", ucWebsiteRoute()),
		cliapp.SingleSource(cliapp.QuarkSource, "Quark Cloud Drive (夸克网盘)", quarkWebsiteRoute()),
		cliapp.SingleSource(cliapp.LanZouSource, "LanZou Cloud (蓝奏云)", lanZouWebsiteRoute()),
		cliapp.SingleSource(cliapp.PoolSourceID, "Private storage pool", poolRoute()),
		cliapp.SingleSource("atomgit", "AtomGit repository tree", cliapp.SourceRoute(guideRepositoryTree, prepareAtomGit)),
		cliapp.SingleSource("azureblob", "Azure Blob container", azure),
		cliapp.ServiceSource("baidupan", "Baidu Netdisk",
			cliapp.SourceConnection{Method: "website", Route: baiduWebsiteRoute(), Label: "Website sign-in (browse and download when offered by the website)"},
			cliapp.SourceConnection{Method: "open", Route: &baiduOpen, Label: "Open API with an access token"}),
		cliapp.SingleSource("box", "Box folder", cliapp.SourceRoute(guideBox, prepareBox)),
		cliapp.SingleSource("bunny", "Bunny Storage zone", cliapp.SourceRoute(guideBunny, prepareBunny)),
		cliapp.SingleSource("cnbreleases", "CNB release assets", cliapp.SourceRoute(releaseGuide("Repository (organization/name or organization/team/name)"), prepareCNBRelease)),
		cliapp.SingleSource("codeartsrepo", "CodeArts Repo commit", cliapp.SourceRoute(guideCodeArtsRepo, prepareCodeArtsRepo)),
		cliapp.SingleSource("cloudreve", "Cloudreve V4", cliapp.SourceRoute(guideCloudreve, prepareCloudreve)),
		cliapp.SingleSource("dingtalkdrive", "DingTalk Drive folder", cliapp.SourceRoute(guideDingTalkDrive, prepareDingTalkDrive)),
		cliapp.SingleSource("dropbox", "Dropbox", cliapp.SourceRoute(guideDropbox, prepareDropbox).WithManaged(dropboxAuthorization.ManagedAuthorization)),
		cliapp.SingleSource("fangcloud", "Fangcloud personal folder", cliapp.SourceRoute(guideAccountFolder, prepareFangcloud)),
		cliapp.SingleSource("feishudrive", "Feishu Drive folder", cliapp.SourceRoute(guideFeishu, prepareFeishu)),
		cliapp.SingleSource("ftp", "FTP or FTPS directory", cliapp.SourceRoute(guideFTP, prepareFTP)),
		cliapp.SingleSource("googledrive", "Google Drive", cliapp.SourceRoute(guideGoogleDrive, prepareGoogleDrive).WithManaged(googleDriveAuthorization.ManagedAuthorization)),
		cliapp.SingleSource("githubrepo", "GitHub repository tree", cliapp.SourceRoute(guideRepositoryTree, prepareGitHubRepo)),
		cliapp.SingleSource("githubreleases", "GitHub release assets", cliapp.SourceRoute(releaseGuide("Repository (owner/name)"), prepareGitHubRelease)),
		cliapp.SingleSource("gokuai", "Gokuai enterprise library", cliapp.SourceRoute(guideGokuai, prepareGokuai)),
		cliapp.SingleSource("graphdrive", "Microsoft Graph drive", cliapp.SourceRoute(guideGraphDrive, prepareGraphDrive).WithManaged(graphAuthorization)),
		cliapp.ServiceSource("guangyapan", "Guangya Pan (光鸭云盘)",
			cliapp.SourceConnection{Method: "website", Route: guangyaWebsiteRoute(), Label: "Website sign-in"},
			cliapp.SourceConnection{Method: "open", Route: &guangyaOpen, Label: "Open API with an approved application"}),
		cliapp.SingleSource("ipfs", "IPFS directory via Kubo", cliapp.SourceRoute(guideIPFS, prepareIPFS)),
		cliapp.SingleSource("kdocs", "KDocs personal folder", cliapp.SourceRoute(guideKDocs, prepareKDocs)),
		cliapp.ServiceSource("mediafire", "MediaFire",
			cliapp.SourceConnection{Method: "website", Route: mediaFireWebsiteRoute(), Label: "Website sign-in"}),
		cliapp.ServiceSource("pan115", "115 Cloud Drive (115网盘)",
			cliapp.SourceConnection{Method: "website", Route: pan115WebsiteRoute(), Label: "Website sign-in"},
			cliapp.SourceConnection{Method: "open", Route: &open115, Label: "Open API"}),
		cliapp.ServiceSource("pikpak", "PikPak",
			cliapp.SourceConnection{Route: pikPakRoute(),
				SetupHint: "Need a personal access token? Open Account & Security > Connected Apps and grant Read files.\n  https://mypikpak.com/"}),
		cliapp.SingleSource("s3", "S3-compatible object storage", cliapp.SourceRoute(guideS3, prepareS3)),
		cliapp.SingleSource("seafile", "Seafile library", cliapp.SourceRoute(guideSeafile, prepareSeafile)),
		cliapp.SingleSource("sftp", "SFTP directory", cliapp.SourceRoute(guideSFTP, prepareSFTP)),
		cliapp.SingleSource("smb", "SMB share", cliapp.SourceRoute(guideSMB, prepareSMB)),
		cliapp.SingleSource("tencentdocs", "Tencent Docs folder", cliapp.SourceRoute(guideTencentDocs, prepareTencentDocs)),
		cliapp.SingleSource("tencentsmh", "Tencent Cloud SMH space", cliapp.SourceRoute(guideTencentSMH, prepareTencentSMH)),
		cliapp.ServiceSource("tianyipan", "Tianyi Cloud Drive (天翼云盘)",
			cliapp.SourceConnection{Method: "website", Route: tianyiWebsiteRoute(), Label: "Personal website sign-in"}),
		cliapp.SingleSource("upyun", "UPYUN USS bucket", cliapp.SourceRoute(guideUPYUN, prepareUPYUN)),
		cliapp.SingleSource("wecomdrive", "WeCom Wedrive folder", cliapp.SourceRoute(guideWeComDrive, prepareWeComDrive)),
		cliapp.SingleSource("weiyun", "Tencent Weiyun (腾讯微云)", cliapp.SourceRoute(guideWeiyun, prepareWeiyun).WithManaged(weiyunAuthorization)),
		cliapp.SingleSource("yandex", "Yandex Disk", cliapp.SourceRoute(guideYandex, prepareYandex)),
		cliapp.SingleSource("yunpan360", "360 AI Cloud Disk personal root", cliapp.SourceRoute(nil, prepareYunpan360)),
	}
}()

// New constructs a CLI with the built-in sources and the supplied extensions.
func New(sources ...cliapp.Source) (*cliapp.App, error) {
	return cliapp.NewApp(projectSourceProblem, append(builtinSources, sources...)...)
}
