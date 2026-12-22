## 1. SafeHome 监控子系统用例清单

| 编号 | 用例名称 | 参与者 | 完成条件 |
|---|---|---|---|
| ACS-LCV | 通过本地电脑访问监控并查看摄像头画面 | 住户 | 系统在本地电脑上显示指定摄像头的画面 |
| ACS-DCV | 通过互联网访问监控并查看摄像头画面 | 住户 | 住户通过身份验证，系统在标有摄像头编号的窗口中以每秒一帧显示所选画面 |
| ACS-CTL | 调整摄像头方向和缩放 | 住户 | 摄像头按住户的操作调整方向或缩放比例，系统显示调整后的画面 |
| ACS-REC | 选择性录制监控画面 | 住户 | 系统保存住户选择录制的监控画面 |
| ACS-PLY | 回放监控录像 | 住户 | 系统播放住户选定的录像 |
| ACS-PWD | 设置摄像头访问密码 | 住户 | 系统保存指定摄像头的访问密码并启用访问保护 |

登录、浏览平面图、查看缩略图、放大画面和切换摄像头均作为查看监控用例中的步骤或分支处理。

## 2. UML 用例图

```plantuml
@startuml
skinparam monochrome true
skinparam defaultFontName Microsoft YaHei
skinparam shadowing false
left to right direction

actor "住户" as Resident

rectangle "SafeHome 监控子系统" {
  usecase "ACS-LCV\n通过本地电脑访问监控\n并查看摄像头画面" as LCV
  usecase "ACS-DCV\n通过互联网访问监控\n并查看摄像头画面" as DCV
  usecase "ACS-CTL\n调整摄像头方向和缩放" as CTL
  usecase "ACS-REC\n选择性录制监控画面" as REC
  usecase "ACS-PLY\n回放监控录像" as PLY
  usecase "ACS-PWD\n设置摄像头访问密码" as PWD
}

Resident -- LCV
Resident -- DCV
Resident -- CTL
Resident -- REC
Resident -- PLY
Resident -- PWD

@enduml
```

## 3. ACS-DCV 活动图

```plantuml
@startuml
skinparam monochrome true
skinparam defaultFontName Microsoft YaHei
skinparam shadowing false

title ACS-DCV 通过互联网访问监控并查看摄像头画面

start
:通过浏览器访问 SafeHome 网站;
:显示登录页面;

repeat
  :输入用户 ID 和两级密码;
  :检查每级密码是否至少 8 个字符\n并验证身份;
  if (验证通过？) then (是)
    break
  else (否)
    :提示登录失败;
  endif
repeat while (重新登录？) is (是) not (否)

if (已通过身份验证？) then (是)
  :显示主要功能;
else (否)
  stop
endif

:进入监控功能;

repeat
  :显示住宅平面图;
  if (查看所有摄像头缩略图？) then (是)
    :显示所有摄像头的缩略图;
    :选择一个缩略图放大;
  else (否)
    :从平面图选择摄像头;
  endif

  if (确认查看？) then (是)
    if (摄像头设有访问密码？) then (是)
      :输入摄像头访问密码;
      :验证摄像头访问密码;
      if (密码正确？) then (是)
      else (否)
        :提示访问被拒绝;
        stop
      endif
    else (否)
    endif
  else (否)
    stop
  endif

  :打开标有摄像头编号的窗口;
  :以每秒一帧持续显示监控画面;
  :选择切换摄像头或结束查看;
  :关闭当前画面窗口;
repeat while (切换摄像头？) is (是) not (否)

stop
@enduml
```

## 4. ACS-DCV 泳道图

```plantuml
@startuml
skinparam monochrome true
skinparam defaultFontName Microsoft YaHei
skinparam shadowing false

title ACS-DCV 远程查看摄像头画面泳道图

|住户|
start
:通过浏览器访问 SafeHome 网站;

|SafeHome 网站|
:显示登录页面;

repeat
  |住户|
  :输入用户 ID 和两级密码;

  |SafeHome 网站|
  :检查每级密码是否至少 8 个字符\n并验证身份;
  if (验证通过？) then (是)
    break
  else (否)
    :提示登录失败;
  endif

  |住户|
repeat while (重新登录？) is (是) not (否)

|SafeHome 网站|
if (已通过身份验证？) then (是)
  :显示主要功能;
else (否)
  stop
endif

|住户|
:进入监控功能;

repeat
  |监控子系统|
  :显示住宅平面图;

  |住户|
  if (查看所有摄像头缩略图？) then (是)
    |监控子系统|
    :显示所有摄像头的缩略图;
    |住户|
    :选择一个缩略图放大;
  else (否)
    :从平面图选择摄像头;
  endif

  |住户|
  if (确认查看？) then (是)
    |监控子系统|
    if (摄像头设有访问密码？) then (是)
      |住户|
      :输入摄像头访问密码;
      |监控子系统|
      :验证摄像头访问密码;
      if (密码正确？) then (是)
      else (否)
        :提示访问被拒绝;
        stop
      endif
    else (否)
    endif
  else (否)
    stop
  endif

  |监控子系统|
  :打开标有摄像头编号的窗口;
  :以每秒一帧持续显示监控画面;

  |住户|
  :选择切换摄像头或结束查看;

  |监控子系统|
  :关闭当前画面窗口;
  |住户|
repeat while (切换摄像头？) is (是) not (否)

stop
@enduml
```

## 5. 建模推断与待确认规则

**建模推断**

- 除 ACS-DCV 外，其余用例编号均为本次建模自行分配。
- 将网站身份验证与监控业务划分为两个职责泳道。
- 登录验证失败后允许重新登录或退出。
- 查看设有独立密码的摄像头前需要额外验证，验证失败时结束本次查看。
- 住户取消确认或结束查看时，流程终止。切换摄像头时保留网站登录状态。

**待确认规则**

- 两级密码的具体验证顺序、重试次数及账户锁定规则。
- 受保护摄像头的缩略图是否需要访问授权。
- 摄像头密码验证失败或取消查看后，是否应返回平面图重新选择。
- 摄像头离线、网络中断及登录超时的处理方式。
- 本地访问是否采用与远程访问相同的身份验证和画面刷新规则。
