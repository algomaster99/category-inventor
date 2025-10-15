package prompts

import (
	"google.golang.org/genai"
)

var MavenSSL = &genai.Part{
	Text: `The category of the issue is "Maven SSL Issue.
It happens specifically with JDK 11 GA.
The logs show "Could not transfer artifact" for a dependency from repo.maven.apache.org.`,
}

// https://github.com/google/oss-rebuild/pull/896
var mavenSSLFix = &genai.Part{
	Text: `To fix the Maven SSL Issue with JDK 11 GA, add the following JVM options to your build command: -Djdk.tls.client.protocols="TLSv1.2".
This is due to a bug in JDK 11 GA that affects SSL connections: https://bugs.openjdk.org/browse/JDK-8211806`,
}

var Certificate = &genai.Part{
	Text: `The category of the issue is "Certificate Missing or Incomplete".
It happens specifically with all versions of JDK 9 and JDK 10.
The logs show "Unexpected error: java.security.InvalidAlgorithmParameterException: the trustAnchors parameter must be non-empty".`,
}

// https://github.com/google/oss-rebuild/pull/879
var certificateFix = &genai.Part{
	Text: `To fix the Certificate Issue with these JDKs is to iterate over all /etc/ssl/certs/*.pem files and import them into the Java keystore using keytool.
This is due to the fact that certificates are not imported by default in 9 (https://www.oracle.com/java/technologies/javase/9-all-relnotes.html#JDK-8189131) and 10 falls short of importing all necessary certificates.`,
}

var WrongToolchain = &genai.Part{
	Text: `The category of the issue is "Wrong Toolchain".
This happens because the build logs complain 
The logs can convey this error is multiple ways.
1) "Cannot find a Java installation on your machine matching "
2) "No matching toolchains found for requested specification"
3) "Java compilation initialization error invalid source/target release:"
4) "requires Java X to run. You are currently using Java Y."
5) maven-toolchains-plugin errors "Cannot find matching toolchain definitions"
6) "Detected JDK Version: X is not in the allowed range [Y,)."
7) "Source option 5 is no longer supported. Use 6 or later." This happens because the build is using an old Java version that is no longer supported by Java version used in the build logs.`,
}

var wrongToolchainFix = &genai.Part{
	Text: `Follow this markdown table:
If the Error Message Contains... | The Required JDK Version is...
-- | --
"{languageVersion=XX}" | Exactly XX.
"Android Gradle plugin requires Java XX to run" | Exactly XX.
"invalid source release: XX" or "invalid target release: XX" | At least XX.
"Dependency requires at least JVM runtime version XX" | At least XX.
"...is not in the allowed range [XX,)" | At least XX.
"JDK XX or higher is required..." | At least XX.
"...jdk [ version='...' ]" | The number or range inside the quotes (e.g., '1.8' or '[11,)').
"class file version 61.0" | A newer version. This error means a plugin needs a newer JDK; version 61 corresponds to Java 17.`,
}

var ArtifactNotFound = &genai.Part{
	Text: `The category of the issue is "Artifact Not Found".
It happens when the build succeeds but at the we try to get the build artifacts and we get a "cp: cannot stat" error or "No such file or directory" error.
If you see "chmod: cannot access" error with build success, it is the same issue and classify it as "Artifact Not Found".`,
}

// TODO: need to investigate more
var artifactNotFoundFix = &genai.Part{
	Text: `To fix the "Artifact Not Found" issue, you need to identify the correct location of the build artifacts.
This can be done by checking the build logs for lines that indicate where the build outputs are being placed.
Look for lines that mention "BUILD SUCCESS" or similar, and check for any paths mentioned around those lines.
Once you identify the correct path, update your artifact retrieval command to point to this new location.`,
}

var DependencyResolution = &genai.Part{
	Text: `The category of the issue is "Dependency Resolution Failure".
When it happens the build fails with errors "Could not resolve "`,
}

var dependencyResolutionFix = &genai.Part{
	Text: `To fix the Dependency Resolution Failure, you should not edit the pom.xml or build.gradle files directly.
Instead, you see what caused it by examining the build logs for clues about the missing dependencies.
For example, if you see a dependency requires a newer version of Java, you should update the JDK version used in the build environment to meet that requirement.`,
}

var BuildSuccess = &genai.Part{
	Text: `The category of the issue is "Build Success".
It happens when the build completes successfully without any errors.
The logs show "BUILD SUCCESS" or similar messages indicating that the build process finished without issues.`,
}
