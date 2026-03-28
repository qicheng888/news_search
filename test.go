package main

import (
    "log"
    "github.com/playwright-community/playwright-go"
)

func main() {
    // 启动 Playwright
    pw, err := playwright.Run()
    if err != nil {
        log.Fatalf("无法启动 Playwright: %v", err)
    }
    defer pw.Stop()

    // 启动浏览器（无头模式）
    browser, err := pw.Chromium.Launch()
    if err != nil {
        log.Fatalf("无法启动浏览器: %v", err)
    }
    defer browser.Close()

    // 打开一个新页面
    page, err := browser.NewPage()
    if err != nil {
        log.Fatalf("无法创建页面: %v", err)
    }

    // 导航到指定网址
    if _, err = page.Goto("https://www.baidu.com"); err != nil {
        log.Fatalf("无法跳转页面: %v", err)
    }

    title, err := page.Title()
    if err != nil {
        log.Fatalf("获取页面标题失败: %v", err)
    }
    log.Println("安装成功！页面标题是:", title)

}
